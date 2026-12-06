// Package ledger is the only code that moves user.gems. Every write is one
// conditional UPDATE plus one gem_transactions row with the signed amount and
// the balance after it, in one transaction, so sum(amount) per player always
// equals user.gems. Inside a db.Transaction, pass its ctx: the writes then
// join the transaction that holds your locks.
package ledger

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"

	"app/support/apierr"
	"app/support/random"
)

// Options describe a gem write.
type Options struct {
	// Refund marks the player's own gems coming back (a refunded spend). Never income.
	Refund bool
	// AppID is the app the change came from, for spends, refunds and star bounties.
	AppID string
	// Meta is stored as the row's meta document.
	Meta any
}

// ErrNotEnoughGems is the 400 a debit fails with; don't pre-check.
var ErrNotEnoughGems = apierr.BadRequest("Not enough gems")

// ErrPlayerNotFound is the 404 for an unknown player.
var ErrPlayerNotFound = apierr.NotFound("Player not found")

func checkAmount(amount int) error {
	if amount < 0 {
		return apierr.BadRequest("Invalid gem amount")
	}

	return nil
}

// Credit grants gems and returns the new balance. A zero grant writes nothing.
func Credit(ctx context.Context, userID string, amount int, category string, opts Options) (int, error) {
	if err := checkAmount(amount); err != nil {
		return 0, err
	}
	if amount == 0 {
		return Balance(ctx, userID)
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		gems, err := db.SelectOne[int](ctx, `update "user" set gems = gems + ? where id = ? returning gems`, amount, userID)
		if db.IsNotFound(err) {
			return 0, ErrPlayerNotFound
		}
		if err != nil {
			return 0, err
		}

		return gems, log(ctx, userID, amount, gems, category, opts)
	})
}

// Debit spends gems and returns the new balance, or fails with ErrNotEnoughGems.
// The gems >= amount guard is part of the UPDATE, so two concurrent debits can
// never both pass it.
func Debit(ctx context.Context, userID string, amount int, category string, opts Options) (int, error) {
	if err := checkAmount(amount); err != nil {
		return 0, err
	}
	if amount == 0 {
		return Balance(ctx, userID)
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		gems, err := db.SelectOne[int](ctx, `update "user" set gems = gems - ? where id = ? and gems >= ? returning gems`, amount, userID, amount)
		if db.IsNotFound(err) {
			return 0, ErrNotEnoughGems
		}
		if err != nil {
			return 0, err
		}

		return gems, log(ctx, userID, -amount, gems, category, opts)
	})
}

// Balance is the player's balance (404 for an unknown player).
func Balance(ctx context.Context, userID string) (int, error) {
	gems, err := db.SelectOne[int](ctx, `select gems from "user" where id = ?`, userID)
	if db.IsNotFound(err) {
		return 0, ErrPlayerNotFound
	}

	return gems, err
}

func log(ctx context.Context, userID string, amount, balance int, category string, opts Options) error {
	var meta *string
	if opts.Meta != nil {
		raw, err := json.Marshal(opts.Meta)
		if err != nil {
			return err
		}
		s := string(raw)
		meta = &s
	}
	var appID *string
	if opts.AppID != "" {
		appID = &opts.AppID
	}
	_, err := db.Exec(ctx, `insert into gem_transactions (id, user_id, amount, balance_after, category, refund, app_id, meta)
		values (?, ?, ?, ?, ?, ?, ?, ?::jsonb)`, random.ID(), userID, amount, balance, category, opts.Refund, appID, meta)

	return err
}

func jsonText(v any) (string, error) {
	raw, err := json.Marshal(v)

	return string(raw), err
}
