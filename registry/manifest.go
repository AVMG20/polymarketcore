package registry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/models"
	"app/support/apierr"
)

// ReservedSlugs are the hub's own ledger categories: a game slug is a category
// too, so manifests can't use these.
var ReservedSlugs = []string{"admin", "daily", "welcome"}

// Manifest is a checked PUT /manifest body (contract §2).
type Manifest struct {
	// RepoURL is nil when omitted (leave the app's repo URL alone); a nil
	// inner pointer clears it.
	RepoURL **string
	Games   []ManifestGame
}

// ManifestGame is one declared game.
type ManifestGame struct {
	Slug        string
	Name        string
	Tagline     *string
	Description *string
	PlayPath    string
	Icon        *string
	Cover       *string
	Video       *string
	Accent      *string
	// Visibility is "" when omitted: draft for unverified apps, public for verified ones.
	Visibility string
	Stars      []ManifestStar
}

// ManifestStar is one declared level.
type ManifestStar struct {
	Key         string
	Name        string
	Description *string
}

// ManifestGameResult is what PUT /manifest answers per game.
type ManifestGameResult struct {
	Slug       string `json:"slug"`
	Stars      int    `json:"stars"`
	Visibility string `json:"visibility"`
}

// ApplyManifest upserts an app's games and stars by slug and key, retires
// whatever the manifest no longer lists, and sets the repo URL when sent.
// The upsert only updates a slug this app owns, so a slug taken by another
// app (even one claimed a moment ago by a parallel call) returns no row: 403.
func ApplyManifest(ctx context.Context, appID string, m Manifest) ([]ManifestGameResult, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]ManifestGameResult, error) {
		// One manifest at a time per app, so two deploys can't interleave retirements.
		if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtext(?))`, "pnx_manifest:"+appID); err != nil {
			return nil, err
		}
		verified, err := db.SelectOne[bool](ctx, `select verified from apps where id = ?`, appID)
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
		if m.RepoURL != nil {
			if _, err := db.Exec(ctx, `update apps set repo_url = ? where id = ? and repo_url is distinct from ?`, *m.RepoURL, appID, *m.RepoURL); err != nil {
				return nil, err
			}
		}
		defaultVisibility := "draft"
		if verified {
			defaultVisibility = "public"
		}

		results := make([]ManifestGameResult, 0, len(m.Games))
		slugs := make([]string, 0, len(m.Games))
		for i, game := range m.Games {
			visibility := game.Visibility
			if visibility == "" {
				visibility = defaultVisibility
			}
			res, err := db.Exec(ctx, `insert into games (slug, app_id, name, tagline, description, play_path, icon, cover, video, accent, position, visibility, retired_at)
				values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, null)
				on conflict (slug) do update set name = excluded.name, tagline = excluded.tagline, description = excluded.description,
					play_path = excluded.play_path, icon = excluded.icon, cover = excluded.cover, video = excluded.video, accent = excluded.accent,
					position = excluded.position, visibility = excluded.visibility, retired_at = null, updated_at = now()
				where games.app_id = excluded.app_id`,
				game.Slug, appID, game.Name, game.Tagline, game.Description, game.PlayPath, game.Icon, game.Cover, game.Video, game.Accent, i, visibility)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil, apierr.Forbidden(fmt.Sprintf("games[%d].slug: %s belongs to another app, choose another slug", i, game.Slug))
			}

			keys := make([]string, 0, len(game.Stars))
			for j, star := range game.Stars {
				if _, err := db.Exec(ctx, `insert into game_stars (game, key, position, name, description, retired_at) values (?, ?, ?, ?, ?, null)
					on conflict (game, key) do update set position = excluded.position, name = excluded.name, description = excluded.description, retired_at = null`,
					game.Slug, star.Key, j+1, star.Name, star.Description); err != nil {
					return nil, err
				}
				keys = append(keys, star.Key)
			}
			retire := `update game_stars set retired_at = now() where game = ? and retired_at is null`
			args := []any{game.Slug}
			if len(keys) > 0 {
				retire += ` and key not in (?)`
				args = append(args, db.In(keys))
			}
			if _, err := db.Exec(ctx, retire, args...); err != nil {
				return nil, err
			}
			results = append(results, ManifestGameResult{Slug: game.Slug, Stars: len(game.Stars), Visibility: visibility})
			slugs = append(slugs, game.Slug)
		}

		retire := `update games set retired_at = now(), updated_at = now() where app_id = ? and retired_at is null`
		args := []any{appID}
		if len(slugs) > 0 {
			retire += ` and slug not in (?)`
			args = append(args, db.In(slugs))
		}
		if _, err := db.Exec(ctx, retire, args...); err != nil {
			return nil, err
		}

		return results, nil
	})
}

// GameCounts reports whether stars in a game count: public, not retired, of an active and verified app.
func GameCounts(visibility string, retiredAt *time.Time, appStatus string, appVerified bool) bool {
	return visibility == "public" && retiredAt == nil && appStatus == "active" && appVerified
}

// CountedGameSQL is the condition for a counted game, with games as g and apps as a.
const CountedGameSQL = `g.visibility = 'public' and g.retired_at is null and a.status = 'active' and a.verified`

// LevelHolders counts players at or above each level from per-(game, level) counts.
type LevelCount struct {
	Game  string
	Stars int
	N     int
}

// Holders is how many players hold level or higher in game.
func Holders(counts []LevelCount, game string, level int) int {
	total := 0
	for _, c := range counts {
		if c.Game == game && c.Stars >= level {
			total += c.N
		}
	}

	return total
}

// DeveloperGame is the developer view of a game (GET /api/v1/developer/apps/:id/games).
type DeveloperGame struct {
	Slug       string          `json:"slug"`
	Name       string          `json:"name"`
	Tagline    *string         `json:"tagline"`
	PlayPath   string          `json:"playPath"`
	Retired    bool            `json:"retired"`
	PlayURL    string          `json:"playUrl"`
	Visibility string          `json:"visibility"`
	Counts     bool            `json:"counts"`
	Stars      []DeveloperStar `json:"stars"`
}

// OwnedGame adds the editable display fields for the owner's hub UI.
type OwnedGame struct {
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Tagline     *string         `json:"tagline"`
	Description *string         `json:"description"`
	PlayPath    string          `json:"playPath"`
	Icon        *string         `json:"icon"`
	Cover       *string         `json:"cover"`
	Video       *string         `json:"video"`
	Accent      *string         `json:"accent"`
	Retired     bool            `json:"retired"`
	PlayURL     string          `json:"playUrl"`
	Visibility  string          `json:"visibility"`
	Counts      bool            `json:"counts"`
	Stars       []DeveloperStar `json:"stars"`
}

// DeveloperStar is one level as the developer sees it.
type DeveloperStar struct {
	Key         string  `json:"key"`
	Position    int     `json:"position"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Bounty      int     `json:"bounty"`
	Retired     bool    `json:"retired"`
	Holders     int     `json:"holders"`
}

// OwnedGames is an app's games with every editable field, in manifest order.
func OwnedGames(ctx context.Context, appID, hubURL string) ([]OwnedGame, error) {
	games, err := db.Select[models.Game](ctx, `select `+models.GameColumns+` from games g where g.app_id = ? order by g.position asc, g.slug asc`, appID)
	if err != nil || len(games) == 0 {
		return []OwnedGame{}, err
	}
	slugs := make([]string, len(games))
	for i, g := range games {
		slugs[i] = g.Slug
	}
	stars, err := db.Select[models.GameStar](ctx, `select game, key, position, name, description, retired_at from game_stars where game in (?) order by position asc`, db.In(slugs))
	if err != nil {
		return nil, err
	}
	levels, err := db.Select[LevelCount](ctx, `select game, stars, count(*)::int as n from player_stars where game in (?) and stars >= 1 group by game, stars`, db.In(slugs))
	if err != nil {
		return nil, err
	}
	app, err := Find(ctx, appID)
	if err != nil {
		return nil, err
	}

	out := make([]OwnedGame, 0, len(games))
	for _, g := range games {
		owned := OwnedGame{
			Slug: g.Slug, Name: g.Name, Tagline: g.Tagline, Description: g.Description, PlayPath: g.PlayPath,
			Icon: g.Icon, Cover: g.Cover, Video: g.Video, Accent: g.Accent, Retired: g.RetiredAt != nil, PlayURL: hubURL + "/play/" + g.Slug,
			Visibility: g.Visibility, Counts: app != nil && GameCounts(g.Visibility, g.RetiredAt, app.Status, app.Verified),
			Stars: []DeveloperStar{},
		}
		for _, s := range stars {
			if s.Game != g.Slug {
				continue
			}
			owned.Stars = append(owned.Stars, DeveloperStar{
				Key: s.Key, Position: s.Position, Name: s.Name, Description: s.Description,
				Bounty: economy.StarBounty(s.Position), Retired: s.RetiredAt != nil, Holders: Holders(levels, s.Game, s.Position),
			})
		}
		out = append(out, owned)
	}

	return out, nil
}

// DeveloperGames is the developer API's view: OwnedGames without the display fields.
func DeveloperGames(ctx context.Context, appID, hubURL string) ([]DeveloperGame, error) {
	owned, err := OwnedGames(ctx, appID, hubURL)
	if err != nil {
		return nil, err
	}
	out := make([]DeveloperGame, len(owned))
	for i, g := range owned {
		out[i] = DeveloperGame{Slug: g.Slug, Name: g.Name, Tagline: g.Tagline, PlayPath: g.PlayPath, Retired: g.Retired, PlayURL: g.PlayURL, Visibility: g.Visibility, Counts: g.Counts, Stars: g.Stars}
	}

	return out, nil
}

// GameChanges are an owner's edits to a game; nil leaves a field alone.
type GameChanges struct {
	Name        *string
	Tagline     **string
	Description **string
	PlayPath    *string
	Icon        **string
	Cover       **string
	Video       **string
	Accent      **string
	Visibility  string
}

// UpdateGame applies an owner's edits to one of their app's games.
func UpdateGame(ctx context.Context, appID, slug string, c GameChanges) error {
	sets, args := []string{"updated_at = now()"}, []any{}
	add := func(column string, value any) {
		sets, args = append(sets, column+" = ?"), append(args, value)
	}
	if c.Name != nil {
		add("name", *c.Name)
	}
	for column, value := range map[string]**string{"tagline": c.Tagline, "description": c.Description, "icon": c.Icon, "cover": c.Cover, "video": c.Video, "accent": c.Accent} {
		if value != nil {
			add(column, *value)
		}
	}
	if c.PlayPath != nil {
		add("play_path", *c.PlayPath)
	}
	if c.Visibility != "" {
		add("visibility", c.Visibility)
	}
	_, err := db.Exec(ctx, `update games set `+strings.Join(sets, ", ")+` where slug = ? and app_id = ?`, append(args, slug, appID)...)

	return err
}
