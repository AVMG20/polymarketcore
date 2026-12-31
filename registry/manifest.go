package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/models"
	"app/support/apierr"
	"app/support/jsjson"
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
	// Visibility is "" when omitted: a new game is public, a known one stays as it is.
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

// declared is what a manifest said about a game, as games.manifest keeps it.
type declared struct {
	Name        string  `json:"name"`
	Tagline     *string `json:"tagline"`
	Description *string `json:"description"`
	PlayPath    string  `json:"playPath"`
	Icon        *string `json:"icon"`
	Cover       *string `json:"cover"`
	Video       *string `json:"video"`
	Accent      *string `json:"accent"`
	Visibility  string  `json:"visibility,omitempty"`
}

// keepEdits is the update of one column: a value the app already declared
// last time leaves the column (and an edit made in the hub) alone.
func keepEdits(column, key string) string {
	return fmt.Sprintf(`%[1]s = case when games.manifest is not null and games.manifest->>'%[2]s' is not distinct from excluded.manifest->>'%[2]s'
		then games.%[1]s else excluded.%[1]s end`, column, key)
}

// upsertGame inserts a declared game or updates the fields whose declared
// value changed. A game from before games.manifest existed keeps its
// visibility: the hub can't tell whether its owner chose it.
var upsertGame = `insert into games (slug, app_id, name, tagline, description, play_path, icon, cover, video, accent, position, visibility, manifest, retired_at)
	values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, null)
	on conflict (slug) do update set ` + strings.Join([]string{
	keepEdits("name", "name"), keepEdits("tagline", "tagline"), keepEdits("description", "description"), keepEdits("play_path", "playPath"),
	keepEdits("icon", "icon"), keepEdits("cover", "cover"), keepEdits("video", "video"), keepEdits("accent", "accent"),
}, ", ") + `,
		visibility = case when games.manifest is null or games.manifest->>'visibility' is not distinct from excluded.manifest->>'visibility'
			then games.visibility else excluded.visibility end,
		position = excluded.position, manifest = excluded.manifest, retired_at = null, updated_at = now()
	where games.app_id = excluded.app_id
	returning visibility`

// ApplyManifest upserts an app's games and stars by slug and key, retires
// whatever the manifest no longer lists, and sets the repo URL when sent.
// Only values that differ from the app's previous manifest are written, so an
// app that pushes the same manifest on every boot never undoes hub edits.
// The upsert only updates a slug this app owns, so a slug taken by another
// app (even one claimed a moment ago by a parallel call) returns no row: 403.
func ApplyManifest(ctx context.Context, appID string, m Manifest) ([]ManifestGameResult, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]ManifestGameResult, error) {
		// One manifest at a time per app, so two deploys can't interleave retirements.
		if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtext(?))`, "pnx_manifest:"+appID); err != nil {
			return nil, err
		}
		if m.RepoURL != nil {
			if _, err := db.Exec(ctx, `update apps set repo_url = ? where id = ? and repo_url is distinct from ?`, *m.RepoURL, appID, *m.RepoURL); err != nil {
				return nil, err
			}
		}

		results := make([]ManifestGameResult, 0, len(m.Games))
		slugs := make([]string, 0, len(m.Games))
		for i, game := range m.Games {
			wanted := game.Visibility
			if wanted == "" {
				wanted = "public"
			}
			manifest, err := json.Marshal(declared{game.Name, game.Tagline, game.Description, game.PlayPath, game.Icon, game.Cover, game.Video, game.Accent, game.Visibility})
			if err != nil {
				return nil, err
			}
			visibility, err := db.SelectOne[string](ctx, upsertGame,
				game.Slug, appID, game.Name, game.Tagline, game.Description, game.PlayPath, game.Icon, game.Cover, game.Video, game.Accent, i, wanted, string(manifest))
			if db.IsNotFound(err) {
				return nil, apierr.Forbidden(fmt.Sprintf("games[%d].slug: %s belongs to another app, choose another slug", i, game.Slug))
			}
			if err != nil {
				return nil, err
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

// OwnedGame adds the editable display fields and this week's play for the hub's own pages.
type OwnedGame struct {
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Tagline     *string     `json:"tagline"`
	Description *string     `json:"description"`
	PlayPath    string      `json:"playPath"`
	Icon        *string     `json:"icon"`
	Cover       *string     `json:"cover"`
	Video       *string     `json:"video"`
	Accent      *string     `json:"accent"`
	Retired     bool        `json:"retired"`
	PlayURL     string      `json:"playUrl"`
	Visibility  string      `json:"visibility"`
	Counts      bool        `json:"counts"`
	CreatedAt   jsjson.Time `json:"createdAt"`
	WeekPlayers int         `json:"weekPlayers"`
	WeekSeconds int         `json:"weekSeconds"`
	// OpenFeedback is how many feedback threads are open.
	OpenFeedback int             `json:"openFeedback"`
	Stars        []DeveloperStar `json:"stars"`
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
	byApp, err := gamesByApp(ctx, []string{appID}, hubURL)
	if err != nil || byApp[appID] == nil {
		return []OwnedGame{}, err
	}

	return byApp[appID], nil
}

// gamesByApp is OwnedGames for several apps at once, in a fixed number of queries.
func gamesByApp(ctx context.Context, appIDs []string, hubURL string) (map[string][]OwnedGame, error) {
	out := map[string][]OwnedGame{}
	if len(appIDs) == 0 {
		return out, nil
	}
	type gameRow struct {
		models.Game
		AppStatus   string `db:"app_status"`
		AppVerified bool   `db:"app_verified"`
	}
	games, err := db.Select[gameRow](ctx, `select `+models.GameColumns+`, a.status as app_status, a.verified as app_verified
		from games g join apps a on a.id = g.app_id where g.app_id in (?) order by g.position asc, g.slug asc`, db.In(appIDs))
	if err != nil || len(games) == 0 {
		return out, err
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
	week, err := PlayedThisWeek(ctx, slugs)
	if err != nil {
		return nil, err
	}

	type feedbackRow struct {
		Game string
		N    int
	}
	open, err := db.Select[feedbackRow](ctx, `select game, count(*)::int as n from game_feedback where game in (?) and closed_at is null group by game`, db.In(slugs))
	if err != nil {
		return nil, err
	}
	openFeedback := map[string]int{}
	for _, f := range open {
		openFeedback[f.Game] = f.N
	}

	for _, g := range games {
		owned := OwnedGame{
			Slug: g.Slug, Name: g.Name, Tagline: g.Tagline, Description: g.Description, PlayPath: g.PlayPath,
			Icon: g.Icon, Cover: g.Cover, Video: g.Video, Accent: g.Accent, Retired: g.RetiredAt != nil, PlayURL: hubURL + "/play/" + g.Slug,
			Visibility: g.Visibility, Counts: GameCounts(g.Visibility, g.RetiredAt, g.AppStatus, g.AppVerified),
			CreatedAt: jsjson.Time{Time: g.CreatedAt}, WeekPlayers: week[g.Slug].Players, WeekSeconds: week[g.Slug].Seconds,
			OpenFeedback: openFeedback[g.Slug], Stars: []DeveloperStar{},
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
		out[g.AppID] = append(out[g.AppID], owned)
	}

	return out, nil
}

// WeekPlay is a game's play over the last 7 days.
type WeekPlay struct {
	Game    string
	Seconds int
	Players int
}

// PlayedThisWeek is seconds played and distinct players per game over the last 7 days.
func PlayedThisWeek(ctx context.Context, slugs []string) (map[string]WeekPlay, error) {
	out := map[string]WeekPlay{}
	if len(slugs) == 0 {
		return out, nil
	}
	rows, err := db.Select[WeekPlay](ctx, `select game, sum(active_seconds)::int as seconds, count(distinct user_id)::int as players from play_sessions
		where game in (?) and started_at >= now() - interval '7 days' and active_seconds > 0 group by game`, db.In(slugs))
	for _, r := range rows {
		out[r.Game] = r
	}

	return out, err
}

// AppWithGames is an app and its games, as the hub's My games and admin pages list them.
type AppWithGames struct {
	AppInfo
	GameList []OwnedGame `json:"gameList"`
}

// ListAppsWithGames is ListApps with every app's games.
func ListAppsWithGames(ctx context.Context, ownerUserID, hubURL string) ([]AppWithGames, error) {
	apps, err := ListApps(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	games, err := gamesByApp(ctx, ids, hubURL)
	if err != nil {
		return nil, err
	}
	out := make([]AppWithGames, len(apps))
	for i, a := range apps {
		out[i] = AppWithGames{AppInfo: a, GameList: games[a.ID]}
		if out[i].GameList == nil {
			out[i].GameList = []OwnedGame{}
		}
	}

	return out, nil
}

// AwaitingReview counts the active apps with a public game that no admin has verified yet.
func AwaitingReview(ctx context.Context) (int, error) {
	return db.SelectOne[int](ctx, `select count(*)::int from apps a where a.status = 'active' and not a.verified
		and exists(select 1 from games g where g.app_id = a.id and g.retired_at is null and g.visibility = 'public')`)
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

// PublishDrafts makes an app's draft games public.
func PublishDrafts(ctx context.Context, appID string) error {
	_, err := db.Exec(ctx, `update games set visibility = 'public', updated_at = now() where app_id = ? and visibility = 'draft' and retired_at is null`, appID)

	return err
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
