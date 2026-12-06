// Package stars sets star levels and pays their bounties. A level is 0-10 per
// player and game: the game's current verdict, which can go down. Only games
// that are public, not retired, of an active and verified app count toward
// totals, titles and the leaderboard, and only they pay bounties.
package stars

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/ledger"
	"app/registry"
	"app/support/apierr"
	"app/support/random"
)

// Count is a player's total: the sum of their current levels in counted games.
func Count(ctx context.Context, userID string) (int, error) {
	return db.SelectOne[int](ctx, `select coalesce(sum(ps.stars), 0)::int from player_stars ps
		join games g on g.slug = ps.game join apps a on a.id = g.app_id
		where ps.user_id = ? and `+registry.CountedGameSQL, userID)
}

// Summary is a player's counted total and title.
func Summary(ctx context.Context, userID string) (int, string, error) {
	total, err := Count(ctx, userID)

	return total, economy.TitleFor(total), err
}

// Set is a PUT /stars request (contract §2).
type Set struct {
	AppID    string
	PlayerID string
	Game     string
	Stars    int
	Seq      int64
}

// Result is the PUT /stars response.
type Result struct {
	// Applied is false when seq was not above the stored one: nothing changed.
	Applied bool   `json:"applied"`
	Stars   int    `json:"stars"`
	Best    int    `json:"best"`
	Bounty  int    `json:"bounty"`
	Total   int    `json:"total"`
	Title   string `json:"title"`
}

func maxLevel(ctx context.Context, game string) (int, error) {
	n, err := db.SelectOne[int](ctx, `select count(*)::int from game_stars where game = ? and retired_at is null`, game)

	return min(n, economy.MaxStarsPerGame), err
}

// Apply sets a player's level in a game. It applies only when seq is above
// the stored seq. Lock order is app (share) → player → level row, the same as
// Verify: the player row is locked, then the level row is read and written
// inside the lock, so concurrent sets settle on the highest seq. Bounties pay
// only levels above paid_best, raised by an integer compare-and-set, so losing
// and regaining levels pays nothing and no level pays twice.
func Apply(ctx context.Context, in Set) (Result, error) {
	type gameRow struct {
		AppID     string
		RetiredAt *time.Time
		Name      string
	}
	game, err := db.SelectOne[gameRow](ctx, `select app_id, retired_at, name from games where slug = ?`, in.Game)
	if db.IsNotFound(err) {
		return Result{}, apierr.NotFound(fmt.Sprintf("Game %s not found: declare it with PUT /api/v1/manifest first", in.Game))
	}
	if err != nil {
		return Result{}, err
	}
	if game.AppID != in.AppID {
		return Result{}, apierr.Forbidden(fmt.Sprintf("Game %s belongs to another app", in.Game))
	}
	if game.RetiredAt != nil {
		return Result{}, apierr.BadRequest(fmt.Sprintf("Game %s is retired: it is missing from your latest manifest", in.Game))
	}
	most, err := maxLevel(ctx, in.Game)
	if err != nil {
		return Result{}, err
	}
	if in.Stars > most {
		return Result{}, apierr.BadRequest(fmt.Sprintf("stars must be between 0 and %d: game %s declares %d stars in its manifest", most, in.Game, most))
	}
	if exists, err := db.SelectOne[bool](ctx, `select exists(select 1 from "user" where id = ?)`, in.PlayerID); err != nil {
		return Result{}, err
	} else if !exists {
		return Result{}, ledger.ErrPlayerNotFound
	}
	if err := registry.AssertConnected(ctx, in.AppID, in.PlayerID); err != nil {
		return Result{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (Result, error) {
		type appRow struct {
			Verified bool
			Status   string
		}
		app, err := db.SelectOne[appRow](ctx, `select verified, status from apps where id = ? for share`, in.AppID)
		if err != nil && !db.IsNotFound(err) {
			return Result{}, err
		}
		type visRow struct {
			Visibility string
			RetiredAt  *time.Time
		}
		vis, err := db.SelectOne[visRow](ctx, `select visibility, retired_at from games where slug = ?`, in.Game)
		if err != nil && !db.IsNotFound(err) {
			return Result{}, err
		}
		counts := registry.GameCounts(vis.Visibility, vis.RetiredAt, app.Status, app.Verified)

		if _, err := db.Exec(ctx, `select id from "user" where id = ? for update`, in.PlayerID); err != nil {
			return Result{}, err
		}
		type levelRow struct {
			Stars     int
			BestStars int
			PaidBest  int
			Seq       int64
		}
		current, err := db.SelectOne[levelRow](ctx, `select stars, best_stars, paid_best, seq from player_stars where user_id = ? and game = ? for update`, in.PlayerID, in.Game)
		found := err == nil
		if err != nil && !db.IsNotFound(err) {
			return Result{}, err
		}
		totalBefore, err := Count(ctx, in.PlayerID)
		if err != nil {
			return Result{}, err
		}
		if found && current.Seq >= in.Seq {
			return Result{Applied: false, Stars: current.Stars, Best: current.BestStars, Total: totalBefore, Title: economy.TitleFor(totalBefore)}, nil
		}

		previous := current.Stars
		changed := previous != in.Stars
		row, err := db.SelectOne[levelRow](ctx, `insert into player_stars (user_id, game, stars, best_stars, seq) values (?, ?, ?, ?, ?)
			on conflict (user_id, game) do update set stars = excluded.stars, best_stars = greatest(player_stars.best_stars, excluded.stars),
				seq = excluded.seq, updated_at = case when ? then now() else player_stars.updated_at end
			where player_stars.seq < excluded.seq
			returning stars, best_stars, paid_best, seq`, in.PlayerID, in.Game, in.Stars, in.Stars, in.Seq, changed)
		if db.IsNotFound(err) {
			// Unreachable under the row lock; kept so a stale write can never pass silently.
			return Result{Applied: false, Stars: previous, Best: current.BestStars, Total: totalBefore, Title: economy.TitleFor(totalBefore)}, nil
		}
		if err != nil {
			return Result{}, err
		}

		bounty := 0
		if counts {
			if bounty, err = payNewBests(ctx, in.AppID, in.PlayerID, in.Game, row.PaidBest, row.BestStars); err != nil {
				return Result{}, err
			}
		}
		total, err := Count(ctx, in.PlayerID)
		if err != nil {
			return Result{}, err
		}
		title := economy.TitleFor(total)
		if counts && changed {
			name, err := levelName(ctx, in.Game, in.Stars)
			if err != nil {
				return Result{}, err
			}
			if err := recordEvent(ctx, in.PlayerID, in.Game, game.Name, previous, in.Stars, name, total); err != nil {
				return Result{}, err
			}
		}
		if counts && total > totalBefore && economy.TitleFor(totalBefore) != title {
			if err := ledger.Activity(ctx, in.PlayerID, "title", struct {
				Title string `json:"title"`
				Stars int    `json:"stars"`
			}{title, total}); err != nil {
				return Result{}, err
			}
		}

		return Result{Applied: true, Stars: row.Stars, Best: row.BestStars, Bounty: bounty, Total: total, Title: title}, nil
	})
}

// payNewBests pays the levels between paidBest and best once: an integer CAS on paid_best.
func payNewBests(ctx context.Context, appID, userID, game string, paidBest, best int) (int, error) {
	gems := economy.BountyForLevels(paidBest, best)
	if gems == 0 {
		return 0, nil
	}
	res, err := db.Exec(ctx, `update player_stars set paid_best = ? where user_id = ? and game = ? and paid_best = ? and paid_best < ?`, best, userID, game, paidBest, best)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil
	}
	meta := struct {
		Levels [2]int `json:"levels"`
	}{[2]int{paidBest + 1, best}}
	if _, err := ledger.Credit(ctx, userID, gems, game, ledger.Options{AppID: appID, Meta: meta}); err != nil {
		return 0, err
	}

	return gems, nil
}

func levelName(ctx context.Context, game string, level int) (*string, error) {
	if level < 1 {
		return nil, nil
	}
	name, err := db.SelectOne[string](ctx, `select name from game_stars where game = ? and position = ? and retired_at is null`, game, level)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &name, err
}

// recordEvent keeps one feed event per player and game per burst of changes:
// a change within StarFeedCollapseMinutes of the last one updates that event
// (keeping its starting level) instead of adding another. It runs under the player lock.
func recordEvent(ctx context.Context, userID, game, gameName string, from, to int, name *string, total int) error {
	type recentRow struct {
		ID   string
		From *float64
	}
	recent, err := db.SelectOne[recentRow](ctx, `select id, (payload->>'from')::float8 as "from" from activity_events
		where user_id = ? and type = 'star' and payload->>'game' = ? and created_at > now() - make_interval(mins => ?)
		order by created_at desc limit 1`, userID, game, economy.StarFeedCollapseMinutes)
	hasRecent := err == nil
	if err != nil && !db.IsNotFound(err) {
		return err
	}

	start := from
	if hasRecent && recent.From != nil {
		start = int(*recent.From)
	}
	if hasRecent && start == to {
		_, err := db.Exec(ctx, `delete from activity_events where id = ?`, recent.ID)

		return err
	}
	direction := "down"
	if to > start {
		direction = "up"
	}
	payload, err := json.Marshal(struct {
		Game      string  `json:"game"`
		GameName  string  `json:"gameName"`
		From      int     `json:"from"`
		Stars     int     `json:"stars"`
		Direction string  `json:"direction"`
		Name      *string `json:"name"`
		Total     int     `json:"total"`
	}{game, gameName, start, to, direction, name, total})
	if err != nil {
		return err
	}
	if hasRecent {
		_, err = db.Exec(ctx, `update activity_events set payload = ?::jsonb, created_at = now() where id = ?`, string(payload), recent.ID)

		return err
	}
	_, err = db.Exec(ctx, `insert into activity_events (id, user_id, type, payload) values (?, ?, 'star', ?::jsonb)`, random.ID(), userID, string(payload))

	return err
}

// Paid is what a verification paid.
type Paid struct {
	Players int `json:"players"`
	Gems    int `json:"gems"`
}

// Verify marks an app verified and pays outstanding personal-best bounties in
// its counted games, once. The app row is locked first (sets hold it in share
// mode), and each row pays through the same paid_best CAS as Apply, so
// parallel or repeated verifications find nothing left to pay.
func Verify(ctx context.Context, appID string) (Paid, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (Paid, error) {
		type appRow struct {
			Verified bool
			Status   string
		}
		app, err := db.SelectOne[appRow](ctx, `select verified, status from apps where id = ? for update`, appID)
		if db.IsNotFound(err) {
			return Paid{}, apierr.NotFound(fmt.Sprintf("App %s not found", appID))
		}
		if err != nil {
			return Paid{}, err
		}
		if !app.Verified {
			if _, err := db.Exec(ctx, `update apps set verified = true, verified_at = now() where id = ?`, appID); err != nil {
				return Paid{}, err
			}
		}
		if app.Status != "active" {
			return Paid{}, nil
		}

		type owedRow struct {
			UserID   string
			Game     string
			PaidBest int
			Best     int
		}
		owed, err := db.Select[owedRow](ctx, `select ps.user_id, ps.game, ps.paid_best, ps.best_stars as best from player_stars ps
			join games g on g.slug = ps.game
			where g.app_id = ? and g.visibility = 'public' and g.retired_at is null and ps.paid_best < ps.best_stars
			order by ps.user_id asc, ps.game asc`, appID)
		if err != nil {
			return Paid{}, err
		}
		players := []string{}
		gems := 0
		for _, row := range owed {
			paid, err := payNewBests(ctx, appID, row.UserID, row.Game, row.PaidBest, row.Best)
			if err != nil {
				return Paid{}, err
			}
			if paid > 0 {
				if !slices.Contains(players, row.UserID) {
					players = append(players, row.UserID)
				}
				gems += paid
			}
		}

		return Paid{Players: len(players), Gems: gems}, nil
	})
}
