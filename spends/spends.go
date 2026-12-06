// Package spends lets apps spend players' gems (contract §2 POST /gems/spend)
// and refund their own spends (POST /gems/refund).
package spends

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/ledger"
	"app/models"
	"app/registry"
	"app/support/apierr"
	"app/support/random"
)

// RefundWindow is how long an app may refund a spend.
const RefundWindow = 24 * time.Hour

// Spend is a POST /gems/spend request.
type Spend struct {
	AppID          string
	PlayerID       string
	Amount         int
	Game           string
	Reason         *string
	IdempotencyKey string
}

// Result is a spend's outcome; Replayed is true when the key had been used for this spend before.
type Result struct {
	SpendID  string
	Gems     int
	Replayed bool
}

func assertGameOwner(ctx context.Context, appID, game string) error {
	owner, err := db.SelectOne[string](ctx, `select app_id from games where slug = ?`, game)
	if db.IsNotFound(err) {
		return apierr.NotFound(fmt.Sprintf("Game %s not found: declare it with PUT /api/v1/manifest first", game))
	}
	if err != nil {
		return err
	}
	if owner != appID {
		return apierr.Forbidden(fmt.Sprintf("Game %s belongs to another app", game))
	}

	return nil
}

// Make spends a player's gems for an app.
//
// The spend row and the debit commit together. A concurrent request with the
// same (app, idempotency key) blocks on the unique index until the first one
// commits, then finds the row and replays it. A failed debit rolls the spend
// row back, so the key stays usable once the player can afford it.
//
// Unverified apps may spend at most UnverifiedDailySpendCap gems per player
// per Amsterdam day: the per-(app, player, day) counter is raised by an upsert
// whose WHERE holds the cap, in the same transaction, so parallel spends can
// never pass it together.
func Make(ctx context.Context, in Spend) (Result, error) {
	for attempt := 0; ; attempt++ {
		if err := assertGameOwner(ctx, in.AppID, in.Game); err != nil {
			return Result{}, err
		}
		if exists, err := db.SelectOne[bool](ctx, `select exists(select 1 from "user" where id = ?)`, in.PlayerID); err != nil {
			return Result{}, err
		} else if !exists {
			return Result{}, ledger.ErrPlayerNotFound
		}
		if err := registry.AssertConnected(ctx, in.AppID, in.PlayerID); err != nil {
			return Result{}, err
		}

		created, err := db.TransactionValue(ctx, func(ctx context.Context) (*Result, error) {
			verified, err := db.SelectOne[bool](ctx, `select verified from apps where id = ? for share`, in.AppID)
			if err != nil && !db.IsNotFound(err) {
				return nil, err
			}
			type spendRow struct {
				ID        string
				CreatedAt time.Time
			}
			spend, err := db.SelectOne[spendRow](ctx, `insert into gem_spends (id, app_id, idempotency_key, user_id, game, amount, reason)
				values (?, ?, ?, ?, ?, ?, ?) on conflict (app_id, idempotency_key) do nothing returning id, created_at`,
				random.ID(), in.AppID, in.IdempotencyKey, in.PlayerID, in.Game, in.Amount, in.Reason)
			if db.IsNotFound(err) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			// The spend's own day, so a refund frees room on the same counter row.
			if !verified {
				if err := raiseDailySpend(ctx, in.AppID, in.PlayerID, in.Amount, economy.Day(spend.CreatedAt)); err != nil {
					return nil, err
				}
			}
			meta := struct {
				SpendID string  `json:"spendId"`
				Reason  *string `json:"reason"`
			}{spend.ID, in.Reason}
			gems, err := ledger.Debit(ctx, in.PlayerID, in.Amount, in.Game, ledger.Options{AppID: in.AppID, Meta: meta})
			if err != nil {
				return nil, err
			}
			if _, err := db.Exec(ctx, `update gem_spends set gems_after = ? where id = ?`, gems, spend.ID); err != nil {
				return nil, err
			}

			return &Result{SpendID: spend.ID, Gems: gems}, nil
		})
		if err != nil {
			return Result{}, err
		}
		if created != nil {
			return *created, nil
		}

		existing, err := db.SelectOne[models.GemSpend](ctx, `select id, app_id, idempotency_key, user_id, game, amount, reason, gems_after, refunded_at, created_at
			from gem_spends where app_id = ? and idempotency_key = ?`, in.AppID, in.IdempotencyKey)
		if db.IsNotFound(err) {
			// The holder of the key rolled back between our conflict and this read: try again.
			if attempt < 3 {
				continue
			}

			return Result{}, apierr.Conflict("Spend in progress, retry")
		}
		if err != nil {
			return Result{}, err
		}
		if existing.UserID != in.PlayerID || existing.Amount != in.Amount || existing.Game != in.Game {
			return Result{}, apierr.Conflict("idempotencyKey was already used for a different spend (playerId, amount or game differ): use a new key for a new spend")
		}

		return Result{SpendID: existing.ID, Gems: existing.GemsAfter, Replayed: true}, nil
	}
}

func raiseDailySpend(ctx context.Context, appID, userID string, amount int, day string) error {
	capErr := apierr.BadRequest(fmt.Sprintf("Unverified apps may spend at most %d gems per player per day (Europe/Amsterdam); this spend would pass it", economy.UnverifiedDailySpendCap))
	if amount > economy.UnverifiedDailySpendCap {
		return capErr
	}
	_, err := db.SelectOne[int](ctx, `insert into app_daily_spends (app_id, user_id, day, spent) values (?, ?, ?::date, ?)
		on conflict (app_id, user_id, day) do update set spent = app_daily_spends.spent + excluded.spent
		where app_daily_spends.spent + excluded.spent <= ?
		returning spent`, appID, userID, day, amount, economy.UnverifiedDailySpendCap)
	if db.IsNotFound(err) {
		return capErr
	}

	return err
}

// Refund refunds one of the app's own spends, within RefundWindow, once. The
// conditional update on refunded_at IS NULL is the guard; only the request
// that flips it credits the gems back.
func Refund(ctx context.Context, appID, spendID string) (int, error) {
	gems, err := db.TransactionValue(ctx, func(ctx context.Context) (*int, error) {
		spend, err := db.SelectOne[models.GemSpend](ctx, `update gem_spends set refunded_at = now()
			where id = ? and app_id = ? and refunded_at is null and created_at > now() - make_interval(hours => ?)
			returning id, app_id, idempotency_key, user_id, game, amount, reason, gems_after, refunded_at, created_at`,
			spendID, appID, int(RefundWindow/time.Hour))
		if db.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		// A refund frees its room under the unverified daily cap (no-op without a counter row).
		if _, err := db.Exec(ctx, `update app_daily_spends set spent = greatest(spent - ?, 0) where app_id = ? and user_id = ? and day = ?::date`,
			spend.Amount, appID, spend.UserID, economy.Day(spend.CreatedAt)); err != nil {
			return nil, err
		}
		meta := struct {
			SpendID string `json:"spendId"`
		}{spend.ID}
		gems, err := ledger.Credit(ctx, spend.UserID, spend.Amount, spend.Game, ledger.Options{Refund: true, AppID: appID, Meta: meta})

		return &gems, err
	})
	if err != nil {
		return 0, err
	}
	if gems != nil {
		return *gems, nil
	}

	// Nothing flipped: read the row only to say why.
	spend, err := db.SelectOne[models.GemSpend](ctx, `select id, app_id, idempotency_key, user_id, game, amount, reason, gems_after, refunded_at, created_at from gem_spends where id = ?`, spendID)
	if db.IsNotFound(err) {
		return 0, apierr.NotFound(fmt.Sprintf("Spend %s not found", spendID))
	}
	if err != nil {
		return 0, err
	}
	if spend.AppID != appID {
		return 0, apierr.Forbidden(fmt.Sprintf("Spend %s belongs to another app", spendID))
	}
	if spend.RefundedAt != nil {
		return 0, apierr.BadRequest(fmt.Sprintf("Spend %s was already refunded", spendID))
	}

	return 0, apierr.BadRequest(fmt.Sprintf("Spend %s is older than %d hours and can no longer be refunded", spendID, int(RefundWindow/time.Hour)))
}
