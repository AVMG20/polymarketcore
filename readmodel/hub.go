// Package readmodel builds what the hub's pages and session API show. Every
// function runs a fixed number of queries, never one per player or game, and
// joins in memory. Field order follows resources/js/shared/types/api.ts.
package readmodel

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/models"
	"app/registry"
	"app/support/apierr"
	"app/support/jsjson"
)

// Viewer is who is looking: the signed-in player and whether they're an admin.
type Viewer struct {
	ID    string
	Admin bool
}

// PlayerRef is everything a name and avatar need.
type PlayerRef struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Image    *string `json:"image"`
	Emblem   *string `json:"emblem"`
	Prestige int     `json:"prestige"`
}

// listedTo is who sees a game: everyone once it's public and its app is
// verified; before that only the app owner (and admins, who see everything).
func listedTo(viewer *Viewer) (string, []any) {
	switch {
	case viewer != nil && viewer.Admin:
		return "true", nil
	case viewer != nil:
		return "((g.visibility = 'public' and a.verified) or a.owner_user_id = ?)", []any{viewer.ID}
	}

	return "(g.visibility = 'public' and a.verified)", nil
}

// ShowcaseGame is a public landing-page card: display fields only.
type ShowcaseGame struct {
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	Tagline *string `json:"tagline"`
	Icon    *string `json:"icon"`
	Cover   *string `json:"cover"`
	Video   *string `json:"video"`
	Accent  *string `json:"accent"`
}

// Showcase lists the public verified games for the signed-out landing page, most popular first.
func Showcase(ctx context.Context) ([]ShowcaseGame, error) {
	games, err := Games(ctx, nil, GameFilter{})
	if err != nil {
		return nil, err
	}
	out := make([]ShowcaseGame, len(games))
	for i, g := range games {
		out[i] = ShowcaseGame{Slug: g.Slug, Name: g.Name, Tagline: g.Tagline, Icon: g.Icon, Cover: g.Cover, Video: g.Video, Accent: g.Accent}
	}

	return out, nil
}

// StarLevel is level n of a game.
type StarLevel struct {
	Key         string  `json:"key"`
	Position    int     `json:"position"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Bounty      int     `json:"bounty"`
	Holders     int     `json:"holders"`
}

// GameApp is the app behind a game as its card shows it.
type GameApp struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Origin   string     `json:"origin"`
	Verified bool       `json:"verified"`
	RepoURL  *string    `json:"repoUrl"`
	Owner    *PlayerRef `json:"owner"`
}

// MyLevel is the viewer's level, best and paid level in a game.
type MyLevel struct {
	Stars int `json:"stars"`
	Best  int `json:"best"`
	Paid  int `json:"paid"`
}

// GameSummary is a game card.
type GameSummary struct {
	CreatedAt   jsjson.Time `json:"createdAt"`
	Players     int         `json:"players"`
	PlaySeconds int         `json:"playSeconds"`
	WeekPlayers int         `json:"weekPlayers"`
	Hot         bool        `json:"hot"`
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Tagline     *string     `json:"tagline"`
	Description *string     `json:"description"`
	PlayPath    string      `json:"playPath"`
	Icon        *string     `json:"icon"`
	Cover       *string     `json:"cover"`
	Video       *string     `json:"video"`
	Accent      *string     `json:"accent"`
	Position    int         `json:"position"`
	Visibility  string      `json:"visibility"`
	Counts      bool        `json:"counts"`
	Offline     bool        `json:"offline"`
	App         GameApp     `json:"app"`
	Stars       []StarLevel `json:"stars"`
	MaxStars    int         `json:"maxStars"`
	Me          *MyLevel    `json:"me"`
	// PlayedAt is when the viewer last had the game open.
	PlayedAt *jsjson.Time `json:"playedAt"`

	popularity float64
}

// GameFilter narrows Games to one game or one owner's games.
type GameFilter struct {
	Slug    string
	OwnerID string
}

type gameRow struct {
	models.Game
	AppName       string     `db:"app_name"`
	AppBaseURL    string     `db:"app_base_url"`
	AppVerified   bool       `db:"app_verified"`
	AppVerifiedAt *time.Time `db:"app_verified_at"`
	AppStatus     string     `db:"app_status"`
	AppRepoURL    *string    `db:"app_repo_url"`
	AppLastSeenAt *time.Time `db:"app_last_seen_at"`
	OwnerID       *string    `db:"owner_id"`
	OwnerName     *string    `db:"owner_name"`
	OwnerImage    *string    `db:"owner_image"`
	OwnerEmblem   *string    `db:"owner_emblem"`
	OwnerPrestige *int       `db:"owner_prestige"`
}

// Games lists the games of active apps that aren't retired, as listedTo
// allows: verified apps first, then the viewer's own unverified ones, each
// most popular first (see popularity).
func Games(ctx context.Context, viewer *Viewer, filter GameFilter) ([]GameSummary, error) {
	visible, args := listedTo(viewer)
	where := []string{"g.retired_at is null", "a.status = 'active'", visible}
	if filter.Slug != "" {
		where, args = append(where, "g.slug = ?"), append(args, filter.Slug)
	}
	if filter.OwnerID != "" {
		where, args = append(where, "a.owner_user_id = ?"), append(args, filter.OwnerID)
	}
	rows, err := db.Select[gameRow](ctx, `select `+models.GameColumns+`, a.name as app_name, a.base_url as app_base_url, a.verified as app_verified, a.verified_at as app_verified_at,
		a.status as app_status, a.repo_url as app_repo_url, a.last_seen_at as app_last_seen_at,
		o.id as owner_id, o.name as owner_name, o.image as owner_image, o.emblem as owner_emblem, o.prestige as owner_prestige
		from games g join apps a on a.id = g.app_id left join "user" o on o.id = a.owner_user_id
		where `+strings.Join(where, " and ")+` order by a.verified desc, g.created_at desc, g.name asc`, args...)
	if err != nil || len(rows) == 0 {
		return []GameSummary{}, err
	}
	slugs := make([]string, len(rows))
	for i, r := range rows {
		slugs[i] = r.Slug
	}

	levels, err := db.Select[models.GameStar](ctx, `select game, key, position, name, description, retired_at from game_stars
		where game in (?) and retired_at is null order by position asc`, db.In(slugs))
	if err != nil {
		return nil, err
	}
	counts, err := db.Select[registry.LevelCount](ctx, `select game, stars, count(*)::int as n from player_stars
		where game in (?) and stars >= 1 group by game, stars`, db.In(slugs))
	if err != nil {
		return nil, err
	}
	mine := map[string]models.PlayerStar{}
	if viewer != nil {
		own, err := db.Select[models.PlayerStar](ctx, `select user_id, game, stars, best_stars, paid_best, seq, updated_at from player_stars
			where user_id = ? and game in (?)`, viewer.ID, db.In(slugs))
		if err != nil {
			return nil, err
		}
		for _, m := range own {
			mine[m.Game] = m
		}
	}
	playedAt := map[string]time.Time{}
	if viewer != nil {
		type playedRow struct {
			Game string
			At   time.Time
		}
		played, err := db.Select[playedRow](ctx, `select game, max(ended_at) as at from play_sessions where user_id = ? and game in (?) group by game`, viewer.ID, db.In(slugs))
		if err != nil {
			return nil, err
		}
		for _, p := range played {
			playedAt[p.Game] = p.At
		}
	}
	week, err := registry.PlayedThisWeek(ctx, slugs)
	if err != nil {
		return nil, err
	}
	scores, err := playScores(ctx)
	if err != nil {
		return nil, err
	}
	top := 0.0
	for _, slug := range slugs {
		top = max(top, scores[slug])
	}
	hot, err := HotGames(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	out := make([]GameSummary, 0, len(rows))
	for _, r := range rows {
		players := 0
		for _, c := range counts {
			if c.Game == r.Slug {
				players += c.N
			}
		}
		defs := []StarLevel{}
		for _, s := range levels {
			if s.Game == r.Slug {
				defs = append(defs, StarLevel{Key: s.Key, Position: s.Position, Name: s.Name, Description: s.Description,
					Bounty: economy.StarBounty(s.Position), Holders: registry.Holders(counts, s.Game, s.Position)})
			}
		}
		var owner *PlayerRef
		if r.OwnerID != nil {
			owner = &PlayerRef{ID: *r.OwnerID, Name: deref(r.OwnerName), Image: r.OwnerImage, Emblem: r.OwnerEmblem, Prestige: derefInt(r.OwnerPrestige)}
		}
		summary := GameSummary{
			CreatedAt: jsjson.Time{Time: r.CreatedAt}, Players: players, PlaySeconds: week[r.Slug].Seconds, WeekPlayers: week[r.Slug].Players, Hot: hot[r.Slug],
			Slug: r.Slug, Name: r.Name, Tagline: r.Tagline, Description: r.Description, PlayPath: r.PlayPath,
			Icon: r.Icon, Cover: r.Cover, Video: r.Video, Accent: r.Accent, Position: r.Position, Visibility: r.Visibility,
			Counts:  registry.GameCounts(r.Visibility, r.RetiredAt, r.AppStatus, r.AppVerified),
			Offline: registry.Offline(r.AppLastSeenAt, now),
			App:     GameApp{ID: r.AppID, Name: r.AppName, Origin: registry.Origin(r.AppBaseURL), Verified: r.AppVerified, RepoURL: r.AppRepoURL, Owner: owner},
			Stars:   defs, MaxStars: len(defs),
		}
		if m, ok := mine[r.Slug]; ok {
			summary.Me = &MyLevel{Stars: m.Stars, Best: m.BestStars, Paid: m.PaidBest}
		}
		if at, ok := playedAt[r.Slug]; ok {
			summary.PlayedAt = &jsjson.Time{Time: at}
		}
		listed := r.CreatedAt
		if r.AppVerifiedAt != nil && r.AppVerifiedAt.After(listed) {
			listed = *r.AppVerifiedAt
		}
		summary.popularity = popularity(scores[r.Slug], top, listed, summary.Offline, now)
		out = append(out, summary)
	}
	slices.SortStableFunc(out, func(a, b GameSummary) int {
		if a.App.Verified != b.App.Verified {
			if a.App.Verified {
				return -1
			}

			return 1
		}

		return cmp.Compare(b.popularity, a.popularity)
	})

	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}

	return *n
}

// TopPlayer is a game's top player.
type TopPlayer struct {
	PlayerRef
	Stars int `json:"stars"`
	Best  int `json:"best"`
}

// GameDetail is GET /api/games/:slug.
type GameDetail struct {
	Game       GameSummary `json:"game"`
	TopPlayers []TopPlayer `json:"topPlayers"`
	Recent     []FeedEvent `json:"recent"`
	Activity   Activity    `json:"activity"`
}

const playerCols = `u.id, u.name, u.image, u.emblem, u.prestige`

// Game is one game's page, or 404.
func Game(ctx context.Context, slug string, viewer *Viewer) (GameDetail, error) {
	games, err := Games(ctx, viewer, GameFilter{Slug: slug})
	if err != nil {
		return GameDetail{}, err
	}
	if len(games) == 0 {
		return GameDetail{}, apierr.NotFound("Game not found")
	}
	top, err := db.Select[TopPlayer](ctx, `select `+playerCols+`, ps.stars, ps.best_stars as best from player_stars ps join "user" u on u.id = ps.user_id
		where ps.game = ? and ps.stars >= 1 order by ps.stars desc, ps.updated_at asc limit 10`, slug)
	if err != nil {
		return GameDetail{}, err
	}
	recent, err := Feed(ctx, FeedFilter{Game: slug, Limit: 10})
	if err != nil {
		return GameDetail{}, err
	}
	activity, err := GameActivity(ctx, slug, economy.Day(time.Now()))
	if err != nil {
		return GameDetail{}, err
	}

	return GameDetail{Game: games[0], TopPlayers: top, Recent: recent, Activity: activity}, nil
}

// totals: stars per player over counted games; held_since is their last level change there.
// ranked: every player, most stars first; ties go to whoever has held their total longest
// (players without stars: whoever joined first).
const totalsCTE = `
	totals as (
		select ps.user_id, sum(ps.stars)::int as stars, max(ps.updated_at) as held_since
		from player_stars ps
		join games g on g.slug = ps.game
		join apps a on a.id = g.app_id
		where g.visibility = 'public' and g.retired_at is null and a.status = 'active' and a.verified
		group by ps.user_id
		having sum(ps.stars) > 0
	), board as (
		select u.id as user_id, coalesce(t.stars, 0)::int as stars, coalesce(t.held_since, u.created_at) as held_since
		from "user" u
		left join totals t on t.user_id = u.id
	), ranked as (
		select b.*,
			(row_number() over (order by b.stars desc, b.held_since asc, b.user_id asc))::int as rank,
			(count(*) over ())::int as total
		from board b
	)`

// MadeGame is a counted game a player made.
type MadeGame struct {
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	Icon   *string `json:"icon"`
	Accent *string `json:"accent"`
}

// LeaderboardEntry is one ranked player.
type LeaderboardEntry struct {
	Rank      int         `json:"rank"`
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Image     *string     `json:"image"`
	Emblem    *string     `json:"emblem"`
	Prestige  int         `json:"prestige"`
	Stars     int         `json:"stars"`
	Title     string      `json:"title"`
	HeldSince jsjson.Time `json:"heldSince"`
	Games     *Levels     `json:"games"`
	MadeGames []MadeGame  `json:"madeGames"`
}

// Leaderboard is GET /api/leaderboard.
type Leaderboard struct {
	Entries []LeaderboardEntry `json:"entries"`
	Total   int                `json:"total"`
	Me      *LeaderboardEntry  `json:"me"`
}

type rankedRow struct {
	Rank      int
	Total     int
	Stars     int
	HeldSince time.Time
	ID        string
	Name      string
	Image     *string
	Emblem    *string
	Prestige  int
}

// Ranking ranks every player by the sum of their current levels in counted
// games: the page, plus the viewer's own row, then their per-game levels and
// the counted games they made.
func Ranking(ctx context.Context, viewerID string, limit, offset int) (Leaderboard, error) {
	rows, err := db.Select[rankedRow](ctx, `with `+totalsCTE+`
		select r.rank, r.total, r.stars, r.held_since, u.id, u.name, u.image, u.emblem, u.prestige
		from ranked r join "user" u on u.id = r.user_id
		where (r.rank > ? and r.rank <= ?) or r.user_id = ?
		order by r.rank`, offset, offset+limit, viewerID)
	if err != nil {
		return Leaderboard{}, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	perGame := map[string]*Levels{}
	made := map[string][]MadeGame{}
	if len(ids) > 0 {
		type levelRow struct {
			UserID string
			Game   string
			Stars  int
		}
		levels, err := db.Select[levelRow](ctx, `select ps.user_id, ps.game, ps.stars from player_stars ps
			join games g on g.slug = ps.game join apps a on a.id = g.app_id
			where ps.user_id in (?) and ps.stars >= 1 and `+registry.CountedGameSQL, db.In(ids))
		if err != nil {
			return Leaderboard{}, err
		}
		for _, l := range levels {
			if perGame[l.UserID] == nil {
				perGame[l.UserID] = &Levels{}
			}
			perGame[l.UserID].Set(l.Game, l.Stars)
		}
		type madeRow struct {
			OwnerID *string
			MadeGame
		}
		games, err := db.Select[madeRow](ctx, `select a.owner_user_id as owner_id, g.slug, g.name, g.icon, g.accent from games g join apps a on a.id = g.app_id
			where a.owner_user_id in (?) and `+registry.CountedGameSQL+` order by g.position asc, g.name asc`, db.In(ids))
		if err != nil {
			return Leaderboard{}, err
		}
		for _, g := range games {
			if g.OwnerID != nil {
				made[*g.OwnerID] = append(made[*g.OwnerID], g.MadeGame)
			}
		}
	}

	entry := func(r rankedRow) LeaderboardEntry {
		games := perGame[r.ID]
		if games == nil {
			games = &Levels{}
		}
		madeGames := made[r.ID]
		if madeGames == nil {
			madeGames = []MadeGame{}
		}

		return LeaderboardEntry{Rank: r.Rank, ID: r.ID, Name: r.Name, Image: r.Image, Emblem: r.Emblem, Prestige: r.Prestige,
			Stars: r.Stars, Title: economy.TitleFor(r.Stars), HeldSince: jsjson.Time{Time: r.HeldSince}, Games: games, MadeGames: madeGames}
	}
	board := Leaderboard{Entries: []LeaderboardEntry{}}
	for _, r := range rows {
		if r.Rank > offset && r.Rank <= offset+limit {
			board.Entries = append(board.Entries, entry(r))
		}
		if viewerID != "" && r.ID == viewerID {
			e := entry(r)
			board.Me = &e
		}
	}
	if len(rows) > 0 {
		board.Total = rows[0].Total
	} else if board.Total, err = db.SelectOne[int](ctx, `select count(*)::int from "user"`); err != nil {
		return Leaderboard{}, err
	}

	return board, nil
}

// MaskEmail shows enough to recognise someone, not to collect addresses: rij****@hotmail.com.
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return firstN(email, 3) + "****"
	}

	return firstN(email[:at], min(3, at)) + "****" + email[at:]
}

func firstN(s string, n int) string {
	units := []rune(s)
	if len(units) < n {
		return s
	}

	return string(units[:n])
}

// AdminPlayer is a row of the admin player list.
type AdminPlayer struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Email      string      `json:"email"`
	Image      *string     `json:"image"`
	Emblem     *string     `json:"emblem"`
	Prestige   int         `json:"prestige"`
	Gems       int         `json:"gems"`
	Stars      int         `json:"stars"`
	Admin      bool        `json:"admin"`
	AdminFixed bool        `json:"adminFixed"`
	CreatedAt  jsjson.Time `json:"createdAt"`
}

// AdminPlayers is GET /api/admin/players.
type AdminPlayers struct {
	Total   int           `json:"total"`
	Players []AdminPlayer `json:"players"`
}

func escapeLike(term string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(term)
}

// PlayersForAdmin lists players newest first, searched by name or email; stars are the counted total.
func PlayersForAdmin(ctx context.Context, q string, limit, offset int, isAdminEmail func(string) bool) (AdminPlayers, error) {
	filter, args := "", []any{}
	if term := strings.TrimSpace(q); term != "" {
		like := "%" + escapeLike(term) + "%"
		filter, args = "where u.name ilike ? or u.email ilike ?", []any{like, like}
	}
	type row struct {
		ID        string
		Name      string
		Email     string
		Image     *string
		Emblem    *string
		Prestige  int
		Gems      int
		Role      string
		CreatedAt time.Time
		Stars     int
		Total     int
	}
	rows, err := db.Select[row](ctx, `with `+totalsCTE+`
		select u.id, u.name, u.email, u.image, u.emblem, u.prestige, u.gems, u.role, u.created_at,
			coalesce(t.stars, 0)::int as stars, (count(*) over ())::int as total
		from "user" u left join totals t on t.user_id = u.id
		`+filter+`
		order by u.created_at desc, u.id
		limit ? offset ?`, append(args, limit, offset)...)
	if err != nil {
		return AdminPlayers{}, err
	}
	out := AdminPlayers{Players: []AdminPlayer{}}
	for _, r := range rows {
		out.Total = r.Total
		fixed := isAdminEmail(r.Email)
		out.Players = append(out.Players, AdminPlayer{ID: r.ID, Name: r.Name, Email: MaskEmail(r.Email), Image: r.Image, Emblem: r.Emblem,
			Prestige: r.Prestige, Gems: r.Gems, Stars: r.Stars, Admin: r.Role == "admin" || fixed, AdminFixed: fixed, CreatedAt: jsjson.Time{Time: r.CreatedAt}})
	}

	return out, nil
}

// SearchPlayer is a search hit.
type SearchPlayer struct {
	PlayerRef
	Rank  int `json:"rank"`
	Stars int `json:"stars"`
}

// SearchPlayers matches names: exact and prefix hits first, then by rank.
func SearchPlayers(ctx context.Context, q string, limit int) ([]SearchPlayer, error) {
	term := strings.TrimSpace(q)
	if term == "" {
		return []SearchPlayer{}, nil
	}
	escaped := escapeLike(term)

	return db.Select[SearchPlayer](ctx, `with `+totalsCTE+`
		select `+playerCols+`, r.rank, r.stars
		from ranked r join "user" u on u.id = r.user_id
		where u.name ilike ?
		order by lower(u.name) = lower(?) desc, u.name ilike ? desc, r.rank
		limit ?`, "%"+escaped+"%", term, escaped+"%", limit)
}

// Rank is the player's leaderboard rank, or nil for an unknown player.
func Rank(ctx context.Context, userID string) (*int, error) {
	rank, err := db.SelectOne[int](ctx, `with `+totalsCTE+` select rank from ranked where user_id = ?`, userID)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &rank, err
}

// FeedEvent is one activity feed event.
type FeedEvent struct {
	ID        string      `json:"id"`
	Type      string      `json:"type"`
	Player    PlayerRef   `json:"player"`
	Payload   jsjson.Raw  `json:"payload"`
	CreatedAt jsjson.Time `json:"createdAt"`
}

// FeedFilter narrows the feed.
type FeedFilter struct {
	Before *time.Time
	Limit  int
	UserID string
	Game   string
}

// Feed lists events newest first: all, one player's, or one game's.
func Feed(ctx context.Context, f FeedFilter) ([]FeedEvent, error) {
	where, args := []string{"true"}, []any{}
	if f.Before != nil {
		where, args = append(where, "e.created_at < ?"), append(args, *f.Before)
	}
	if f.UserID != "" {
		where, args = append(where, "e.user_id = ?"), append(args, f.UserID)
	}
	if f.Game != "" {
		where, args = append(where, "e.payload->>'game' = ?"), append(args, f.Game)
	}
	limit := f.Limit
	if limit == 0 {
		limit = 50
	}
	// The event id is aliased: the player's columns bring their own id.
	type row struct {
		EventID   string
		Type      string
		Payload   jsjson.Raw
		CreatedAt time.Time
		PlayerRef
	}
	rows, err := db.Select[row](ctx, `select e.id as event_id, e.type, e.payload::text as payload, e.created_at, `+playerCols+`
		from activity_events e join "user" u on u.id = e.user_id
		where `+strings.Join(where, " and ")+` order by e.created_at desc limit ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	out := make([]FeedEvent, len(rows))
	for i, r := range rows {
		out[i] = FeedEvent{ID: r.EventID, Type: r.Type, Player: r.PlayerRef, Payload: r.Payload, CreatedAt: jsjson.Time{Time: r.CreatedAt}}
	}

	return out, nil
}

// StarTrack is a player's level in one game on their profile.
type StarTrack struct {
	Game      string       `json:"game"`
	Name      string       `json:"name"`
	Icon      *string      `json:"icon"`
	Accent    *string      `json:"accent"`
	Counts    bool         `json:"counts"`
	Verified  bool         `json:"verified"`
	Retired   bool         `json:"retired"`
	Stars     int          `json:"stars"`
	Best      int          `json:"best"`
	MaxStars  int          `json:"maxStars"`
	UpdatedAt jsjson.Time  `json:"updatedAt"`
	Levels    []TrackLevel `json:"levels"`
}

// TrackLevel is one level on a StarTrack.
type TrackLevel struct {
	Key         string  `json:"key"`
	Position    int     `json:"position"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// ProfilePlayer is the player on their profile.
type ProfilePlayer struct {
	PlayerRef
	Stars     int                `json:"stars"`
	Title     string             `json:"title"`
	NextTitle *economy.NextTitle `json:"nextTitle"`
	Rank      *int               `json:"rank"`
	JoinedAt  jsjson.Time        `json:"joinedAt"`
}

// Profile is GET /api/players/:id.
type Profile struct {
	Player ProfilePlayer `json:"player"`
	Tracks []StarTrack   `json:"tracks"`
	Games  []GameSummary `json:"games"`
	Recent []FeedEvent   `json:"recent"`
}

// PlayerProfile is a player's profile, or 404.
func PlayerProfile(ctx context.Context, playerID string, viewer *Viewer) (Profile, error) {
	type playerRow struct {
		PlayerRef
		CreatedAt time.Time
	}
	player, err := db.SelectOne[playerRow](ctx, `select `+playerCols+`, u.created_at from "user" u where u.id = ?`, playerID)
	if db.IsNotFound(err) {
		return Profile{}, apierr.NotFound("Player not found")
	}
	if err != nil {
		return Profile{}, err
	}
	type levelRow struct {
		Game        string
		Name        string
		Icon        *string
		Accent      *string
		Visibility  string
		RetiredAt   *time.Time
		AppStatus   string
		AppVerified bool
		Stars       int
		BestStars   int
		UpdatedAt   time.Time
	}
	levels, err := db.Select[levelRow](ctx, `select g.slug as game, g.name, g.icon, g.accent, g.visibility, g.retired_at, a.status as app_status, a.verified as app_verified,
		ps.stars, ps.best_stars, ps.updated_at
		from player_stars ps join games g on g.slug = ps.game join apps a on a.id = g.app_id
		where ps.user_id = ? and g.visibility = 'public' and a.verified
		order by ps.stars desc, g.name asc`, playerID)
	if err != nil {
		return Profile{}, err
	}
	rank, err := Rank(ctx, playerID)
	if err != nil {
		return Profile{}, err
	}
	recent, err := Feed(ctx, FeedFilter{UserID: playerID, Limit: 10})
	if err != nil {
		return Profile{}, err
	}
	made, err := Games(ctx, viewer, GameFilter{OwnerID: playerID})
	if err != nil {
		return Profile{}, err
	}
	var defs []models.GameStar
	if len(levels) > 0 {
		slugs := make([]string, len(levels))
		for i, l := range levels {
			slugs[i] = l.Game
		}
		if defs, err = db.Select[models.GameStar](ctx, `select game, key, position, name, description, retired_at from game_stars
			where game in (?) and retired_at is null order by position asc`, db.In(slugs)); err != nil {
			return Profile{}, err
		}
	}

	tracks := make([]StarTrack, 0, len(levels))
	total := 0
	for _, l := range levels {
		trackLevels := []TrackLevel{}
		for _, d := range defs {
			if d.Game == l.Game {
				trackLevels = append(trackLevels, TrackLevel{Key: d.Key, Position: d.Position, Name: d.Name, Description: d.Description})
			}
		}
		counts := registry.GameCounts(l.Visibility, l.RetiredAt, l.AppStatus, l.AppVerified)
		if counts {
			total += l.Stars
		}
		tracks = append(tracks, StarTrack{Game: l.Game, Name: l.Name, Icon: l.Icon, Accent: l.Accent, Counts: counts, Verified: l.AppVerified,
			Retired: l.RetiredAt != nil || l.AppStatus != "active", Stars: l.Stars, Best: l.BestStars, MaxStars: len(trackLevels),
			UpdatedAt: jsjson.Time{Time: l.UpdatedAt}, Levels: trackLevels})
	}

	return Profile{
		Player: ProfilePlayer{PlayerRef: player.PlayerRef, Stars: total, Title: economy.TitleFor(total), NextTitle: economy.NextTitleFor(total),
			Rank: rank, JoinedAt: jsjson.Time{Time: player.CreatedAt}},
		Tracks: tracks, Games: made, Recent: recent,
	}, nil
}

// KnownSlugs reports which of slugs are games the viewer can see (retired ones and disabled apps included).
func KnownSlugs(ctx context.Context, viewer *Viewer, slugs []string) (map[string]bool, error) {
	visible, args := listedTo(viewer)
	found, err := db.Select[string](ctx, `select g.slug from games g join apps a on a.id = g.app_id where g.slug in (?) and `+visible,
		append([]any{db.In(slugs)}, args...)...)
	out := map[string]bool{}
	for _, s := range found {
		out[s] = true
	}

	return out, err
}

// GameRef is what another page needs to name a game.
type GameRef struct {
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	Icon    *string `json:"icon"`
	Accent  *string `json:"accent"`
	OwnerID *string `json:"-"`
}

// MadeBy reports whether the player owns the game's app.
func (g GameRef) MadeBy(userID string) bool { return g.OwnerID != nil && *g.OwnerID == userID }

// VisibleGameSQL is the condition of VisibleGame on games g joined to apps a.
func VisibleGameSQL(viewer *Viewer) (string, []any) {
	visible, args := listedTo(viewer)

	return "(g.retired_at is null and a.status = 'active' and " + visible + ")", args
}

// VisibleGame is a game whose page the viewer can open, or 404 (the rules of Games).
func VisibleGame(ctx context.Context, viewer *Viewer, slug string) (GameRef, error) {
	visible, args := VisibleGameSQL(viewer)
	game, err := db.SelectOne[GameRef](ctx, `select g.slug, g.name, g.icon, g.accent, a.owner_user_id as owner_id from games g join apps a on a.id = g.app_id
		where g.slug = ? and `+visible, append([]any{slug}, args...)...)
	if db.IsNotFound(err) {
		return GameRef{}, apierr.NotFound("Game not found")
	}

	return game, err
}

// Levels maps game slugs to a player's level, keeping the order the rows
// came in, as the JavaScript object the Nuxt hub built did.
type Levels struct {
	slugs  []string
	levels map[string]int
}

// Set records a level.
func (l *Levels) Set(slug string, level int) {
	if l.levels == nil {
		l.levels = map[string]int{}
	}
	if _, ok := l.levels[slug]; !ok {
		l.slugs = append(l.slugs, slug)
	}
	l.levels[slug] = level
}

// Get is the level in a game (0 when the player has none).
func (l *Levels) Get(slug string) int { return l.levels[slug] }

func (l *Levels) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, slug := range l.slugs {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := json.Marshal(slug)
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(l.levels[slug]))
	}
	b.WriteByte('}')

	return []byte(b.String()), nil
}
