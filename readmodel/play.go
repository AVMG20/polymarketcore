package readmodel

import (
	"context"
	"math"
	"sync"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/presence"
)

const (
	// ActivityDays is how many days a game's activity chart shows.
	ActivityDays = 30
	// Hot games: the top few by play time over the last day, above both floors.
	HotGames_      = 3
	HotMinSeconds  = 30 * 60
	HotMinPlayers  = 3
)

// WeekPlaySeconds is seconds played per game over the last 7 days (the popular sort).
func WeekPlaySeconds(ctx context.Context, slugs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(slugs) == 0 {
		return out, nil
	}
	type row struct {
		Game    string
		Seconds int
	}
	rows, err := db.Select[row](ctx, `select game, coalesce(sum(active_seconds), 0)::int as seconds from play_sessions
		where game in (?) and started_at >= now() - interval '7 days' group by game`, db.In(slugs))
	for _, r := range rows {
		out[r.Game] = r.Seconds
	}

	return out, err
}

// HotGames are the most played games of the last day, above both floors.
// Only listed games compete, so the label is the same for every viewer.
func HotGames(ctx context.Context) (map[string]bool, error) {
	slugs, err := db.Select[string](ctx, `select ps.game from play_sessions ps
		join games g on g.slug = ps.game join apps a on a.id = g.app_id
		where ps.ended_at >= now() - interval '1 day' and ps.active_seconds > 0
			and g.visibility = 'public' and g.retired_at is null and a.verified and a.status = 'active'
		group by ps.game
		having sum(ps.active_seconds) >= ? and count(distinct ps.user_id) >= ?
		order by sum(ps.active_seconds) desc
		limit ?`, HotMinSeconds, HotMinPlayers, HotGames_)
	out := map[string]bool{}
	for _, s := range slugs {
		out[s] = true
	}

	return out, err
}

// ActivityDay is one Amsterdam day of a game's play.
type ActivityDay struct {
	Day     string `json:"day"`
	Opens   int    `json:"opens"`
	Players int    `json:"players"`
	Seconds int    `json:"seconds"`
	Peak    int    `json:"peak"`
}

// ActivityTotals sum a game's activity.
type ActivityTotals struct {
	Opens             int `json:"opens"`
	Players           int `json:"players"`
	Seconds           int `json:"seconds"`
	AvgSessionSeconds int `json:"avgSessionSeconds"`
	Peak              int `json:"peak"`
}

// Activity is a game's play over its last ActivityDays days. Anonymous: totals only.
type Activity struct {
	From   string         `json:"from"`
	To     string         `json:"to"`
	Days   []ActivityDay  `json:"days"`
	Totals ActivityTotals `json:"totals"`
}

// GameActivity is a game's last ActivityDays Amsterdam days: opens, players,
// active seconds (by the day a session started) and the peak at once.
func GameActivity(ctx context.Context, slug, today string) (Activity, error) {
	from := economy.AddDays(today, -(ActivityDays - 1))
	start := `(?::date::timestamp at time zone ` + tz + `)`
	days, err := db.Select[ActivityDay](ctx, `with s as (
			select (started_at at time zone `+tz+`)::date as day, count(*)::int as opens,
				count(distinct user_id)::int as players, sum(active_seconds)::int as seconds
			from play_sessions where game = ? and started_at >= `+start+`
			group by 1
		)
		select to_char(d, 'YYYY-MM-DD') as day, coalesce(s.opens, 0) as opens, coalesce(s.players, 0) as players,
			coalesce(s.seconds, 0) as seconds, coalesce(p.peak, 0) as peak
		from generate_series(?::date::timestamp, ?::date::timestamp, '1 day'::interval) as d
		left join s on s.day = d::date
		left join game_daily_peaks p on p.game = ? and p.day = d::date
		order by d`, slug, from, from, today, slug)
	if err != nil {
		return Activity{}, err
	}
	totals, err := db.SelectOne[ActivityTotals](ctx, `select count(*)::int as opens, count(distinct user_id)::int as players,
		coalesce(sum(active_seconds), 0)::int as seconds, 0 as avg_session_seconds, 0 as peak
		from play_sessions where game = ? and started_at >= `+start, slug, from)
	if err != nil {
		return Activity{}, err
	}
	if totals.Opens > 0 {
		totals.AvgSessionSeconds = int(math.Round(float64(totals.Seconds) / float64(totals.Opens)))
	}
	for _, d := range days {
		totals.Peak = max(totals.Peak, d.Peak)
	}

	return Activity{From: from, To: today, Days: days, Totals: totals}, nil
}

// PlayStore saves presence's sessions and peaks. Upserts only ever grow a
// row, so writes that land out of order never lose time.
type PlayStore struct {
	mu    sync.Mutex
	known map[string]bool
	at    time.Time
}

// knownSlugs is the registered games' slugs, cached a minute (sooner when an
// unknown one shows up): sessions for anything else are dropped.
func (s *PlayStore) knownSlugs(ctx context.Context, want []string) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	age := time.Since(s.at)
	missing := false
	for _, slug := range want {
		if !s.known[slug] {
			missing = true
		}
	}
	if s.known == nil || age > time.Minute || (age > 2*time.Second && missing) {
		slugs, err := db.Select[string](ctx, `select slug from games`)
		if err != nil {
			return nil, err
		}
		s.known = map[string]bool{}
		for _, slug := range slugs {
			s.known[slug] = true
		}
		s.at = time.Now()
	}

	return s.known, nil
}

func (s *PlayStore) SaveSessions(ctx context.Context, all []presence.SessionRow) error {
	want := make([]string, len(all))
	for i, r := range all {
		want[i] = r.Game
	}
	known, err := s.knownSlugs(ctx, want)
	if err != nil {
		return err
	}
	for _, r := range all {
		if !known[r.Game] {
			continue
		}
		if _, err := db.Exec(ctx, `insert into play_sessions (id, game, user_id, started_at, ended_at, active_seconds) values (?, ?, ?, ?, ?, ?)
			on conflict (id) do update set ended_at = greatest(play_sessions.ended_at, excluded.ended_at),
				active_seconds = greatest(play_sessions.active_seconds, excluded.active_seconds)`,
			r.ID, r.Game, r.UserID, r.StartedAt, r.EndedAt, r.ActiveSeconds); err != nil {
			return err
		}
	}

	return nil
}

func (s *PlayStore) SavePeaks(ctx context.Context, all []presence.PeakRow) error {
	want := make([]string, len(all))
	for i, r := range all {
		want[i] = r.Game
	}
	known, err := s.knownSlugs(ctx, want)
	if err != nil {
		return err
	}
	top := map[string]presence.PeakRow{}
	for _, r := range all {
		key := r.Game + "|" + r.Day
		if known[r.Game] && (top[key].Game == "" || r.Peak > top[key].Peak) {
			top[key] = r
		}
	}
	for _, r := range top {
		if _, err := db.Exec(ctx, `insert into game_daily_peaks (game, day, peak) values (?, ?::date, ?)
			on conflict (game, day) do update set peak = greatest(game_daily_peaks.peak, excluded.peak)`, r.Game, r.Day, r.Peak); err != nil {
			return err
		}
	}

	return nil
}
