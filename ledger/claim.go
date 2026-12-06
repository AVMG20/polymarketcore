package ledger

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/support/random"
)

// ClaimResult is what a daily claim paid.
type ClaimResult struct {
	// Gems is the balance after the claim.
	Gems int `json:"gems"`
	// Claimed is the gems this claim paid (0 when nothing was claimable).
	Claimed int `json:"claimed"`
	// Days is the days this claim paid for.
	Days int `json:"days"`
}

// ClaimDaily pays every claimable day. Lock-then-read: the user row is locked
// before claimed_through is read, so a burst of parallel claims pays once.
func ClaimDaily(ctx context.Context, userID string, now time.Time) (ClaimResult, error) {
	today := economy.Day(now)

	return db.TransactionValue(ctx, func(ctx context.Context) (ClaimResult, error) {
		type row struct {
			Gems           int
			ClaimedThrough *string
		}
		current, err := db.SelectOne[row](ctx, `select gems, claimed_through::text as claimed_through from "user" where id = ? for update`, userID)
		if db.IsNotFound(err) {
			return ClaimResult{}, ErrPlayerNotFound
		}
		if err != nil {
			return ClaimResult{}, err
		}

		pile := economy.PileFor(current.ClaimedThrough, today)
		if pile.Days == 0 {
			return ClaimResult{Gems: current.Gems}, nil
		}
		if _, err := db.Exec(ctx, `update "user" set claimed_through = ?::date, updated_at = now() where id = ?`, today, userID); err != nil {
			return ClaimResult{}, err
		}
		meta := struct {
			Days    int    `json:"days"`
			Through string `json:"through"`
		}{pile.Days, today}
		gems, err := Credit(ctx, userID, pile.Gems, "daily", Options{Meta: meta})
		if err != nil {
			return ClaimResult{}, err
		}
		if err := Activity(ctx, userID, "claim", struct {
			Days int `json:"days"`
			Gems int `json:"gems"`
		}{pile.Days, pile.Gems}); err != nil {
			return ClaimResult{}, err
		}

		return ClaimResult{Gems: gems, Claimed: pile.Gems, Days: pile.Days}, nil
	})
}

// GrantWelcome pays StarterGems once. Claim-then-reward: only the request that
// flips welcome_granted pays. It runs after sign-up and again from the shared
// props and /api/me, so a failed first attempt is retried on the next page.
// It reports whether this call paid.
func GrantWelcome(ctx context.Context, userID string) (bool, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		res, err := db.Exec(ctx, `update "user" set welcome_granted = true where id = ? and welcome_granted = false`, userID)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, nil
		}
		if _, err := Credit(ctx, userID, economy.StarterGems, "welcome", Options{}); err != nil {
			return false, err
		}

		return true, Activity(ctx, userID, "join", struct{}{})
	})
}

// Activity adds an event to the public feed.
func Activity(ctx context.Context, userID, kind string, payload any) error {
	raw, err := jsonText(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `insert into activity_events (id, user_id, type, payload) values (?, ?, ?, ?::jsonb)`, random.ID(), userID, kind, raw)

	return err
}
