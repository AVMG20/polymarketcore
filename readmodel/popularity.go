package readmodel

import (
	"context"
	"math"
	"strconv"
	"time"

	"go.laravel.com/db"
)

const (
	// PopularityDays is how far back play counts.
	PopularityDays = 30
	// PopularityHalfLifeDays: a day of play counts half after this many days.
	PopularityHalfLifeDays = 5
	// NewcomerBoost is the head start of a just listed game, as a share of the
	// top score, halving every NewcomerHalfLifeDays. It gets a new game seen
	// before it has players, and is gone within two weeks.
	NewcomerBoost        = 0.35
	NewcomerHalfLifeDays = 3
	// OfflinePenalty multiplies the score of a game whose app stopped answering.
	OfflinePenalty = 0.5
)

// playScores rates every game by who played it lately:
//
//  1. a player's day in a game is worth ln(1 + minutes/10), so a marathon is
//     worth a few good sessions, and a quick look almost nothing;
//  2. days fade with a half-life, so the list follows what is played now;
//  3. a player's days add up under a square root, so coming back counts, but
//     five players beat one player five times as devoted.
//
// The maker's own play doesn't count: nobody tests their game to the top.
func playScores(ctx context.Context) (map[string]float64, error) {
	type row struct {
		Game  string
		Score float64
	}
	rows, err := db.Select[row](ctx, `with days as (
			select ps.game, ps.user_id, (ps.started_at at time zone `+tz+`)::date as day,
				sum(ps.active_seconds) / 60.0 as minutes, max(ps.started_at) as last
			from play_sessions ps join games g on g.slug = ps.game join apps a on a.id = g.app_id
			where ps.started_at >= now() - make_interval(days => ?) and ps.active_seconds > 0 and ps.user_id is distinct from a.owner_user_id
			group by 1, 2, 3
		), players as (
			select game, user_id, sum(ln(1 + minutes / 10) * power(0.5, greatest(0, extract(epoch from now() - last)) / 86400 / `+strconv.Itoa(PopularityHalfLifeDays)+`)) as played
			from days group by game, user_id
		)
		select game, sum(sqrt(played))::float8 as score from players group by game`, PopularityDays)
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		out[r.Game] = r.Score
	}

	return out, err
}

// popularity is a game's rank score: its play score, the newcomer boost
// (relative to top, the best play score, so it keeps meaning the same as the
// hub grows) and the offline penalty.
func popularity(played, top float64, listed time.Time, offline bool, now time.Time) float64 {
	age := math.Max(0, now.Sub(listed).Hours()/24)
	score := played + NewcomerBoost*top*math.Pow(0.5, age/NewcomerHalfLifeDays)
	if offline {
		score *= OfflinePenalty
	}

	return score
}
