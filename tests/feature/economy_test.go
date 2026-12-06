package feature_test

import (
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/ledger"
	"app/registry"
	"app/spends"
	"app/tests"
)

// Every test fires a burst of parallel calls: the second of two identical
// calls must never pay or charge again.

func TestDebitRefusesWhatThePlayerCannotAffordAndLogsEveryWrite(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	_, err := ledger.Credit(ctx, player, 50, "admin", ledger.Options{})
	tests.NoErr(t, err)
	_, err = ledger.Debit(ctx, player, 51, "test", ledger.Options{})
	tests.WantStatus(t, err, http.StatusBadRequest, "Not enough gems")
	left, err := ledger.Debit(ctx, player, 50, "test", ledger.Options{})
	tests.NoErr(t, err)
	tests.Equal(t, left, 0)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), 0)
}

func TestParallelDebitsNeverOverdraw(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 100)
	out := tests.Burst(10, func(int) (int, error) { return ledger.Debit(ctx, player, 30, "test", ledger.Options{}) })
	tests.Equal(t, len(out.OK), 3)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusBadRequest), true)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 10)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), 10)
}

func TestWelcomeGrantPaysOnceHoweverOftenItRuns(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set welcome_granted = false where id = ?`, player)
	tests.NoErr(t, err)
	out := tests.Burst(10, func(int) (bool, error) { return ledger.GrantWelcome(ctx, player) })
	granted := 0
	for _, ok := range out.OK {
		if ok {
			granted++
		}
	}
	tests.Equal(t, len(out.Failed), 0)
	tests.Equal(t, granted, 1)
	tests.Equal(t, tests.GemsOf(t, ctx, player), economy.StarterGems)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), economy.StarterGems)
}

func TestParallelDailyClaimsPayOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	out := tests.Burst(10, func(int) (ledger.ClaimResult, error) { return ledger.ClaimDaily(ctx, player, time.Now()) })
	tests.Equal(t, len(out.Failed), 0)
	paid, total := 0, 0
	for _, r := range out.OK {
		if r.Claimed > 0 {
			paid++
		}
		total += r.Claimed
	}
	tests.Equal(t, paid, 1)
	tests.Equal(t, total, economy.DailyGems)
	tests.Equal(t, tests.GemsOf(t, ctx, player), economy.DailyGems)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), economy.DailyGems)
}

func TestASecondClaimTheSameDayPaysNothing(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	_, err := ledger.ClaimDaily(ctx, player, time.Now())
	tests.NoErr(t, err)
	again, err := ledger.ClaimDaily(ctx, player, time.Now())
	tests.NoErr(t, err)
	tests.Equal(t, again, ledger.ClaimResult{Gems: economy.DailyGems, Claimed: 0, Days: 0})
}

func TestALongAbsencePaysTheCappedPile(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set claimed_through = ? where id = ?`, economy.AddDays(economy.Day(time.Now()), -40), player)
	tests.NoErr(t, err)
	r, err := ledger.ClaimDaily(ctx, player, time.Now())
	tests.NoErr(t, err)
	tests.Equal(t, r.Claimed, economy.ClaimCapGems)
}

func reason(s string) *string { return &s }

func TestParallelSpendsWithTheSameKeyChargeOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 500)
	in := spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 25, Game: app.Game, Reason: reason("test"), IdempotencyKey: "same-key-123"}
	out := tests.Burst(10, func(int) (spends.Result, error) { return spends.Make(ctx, in) })
	tests.Equal(t, len(out.Failed), 0)
	ids := map[string]bool{}
	for _, r := range out.OK {
		ids[r.SpendID] = true
		tests.Equal(t, r.Gems, 475)
	}
	tests.Equal(t, len(ids), 1)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 475)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), 475)
}

func TestReplayingAKeyWithADifferentAmountIsAConflict(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 500)
	_, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 25, Game: app.Game, IdempotencyKey: "key-mismatch"})
	tests.NoErr(t, err)
	_, err = spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 30, Game: app.Game, IdempotencyKey: "key-mismatch"})
	tests.WantStatus(t, err, http.StatusConflict)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 475)
}

func TestAKeyReplayedForAnotherPlayerConflictsAndAnotherAppMayReuseIt(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	other := tests.CreateAppWithGame(t, ctx, 3)
	alice := tests.CreateConnectedPlayer(t, ctx, app.AppID, 100)
	bob := tests.CreateConnectedPlayer(t, ctx, app.AppID, 100)
	tests.NoErr(t, registry.RecordConnection(ctx, alice, other.AppID))
	_, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: alice, Amount: 5, Game: app.Game, IdempotencyKey: "key-shared-1"})
	tests.NoErr(t, err)
	out := tests.Burst(10, func(int) (spends.Result, error) {
		return spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: bob, Amount: 5, Game: app.Game, IdempotencyKey: "key-shared-1"})
	})
	tests.Equal(t, len(out.OK), 0)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusConflict), true)
	tests.Equal(t, tests.GemsOf(t, ctx, bob), 100)
	r, err := spends.Make(ctx, spends.Spend{AppID: other.AppID, PlayerID: alice, Amount: 5, Game: other.Game, IdempotencyKey: "key-shared-1"})
	tests.NoErr(t, err)
	tests.Equal(t, r.Gems, 90)
	tests.Equal(t, r.Replayed, false)
}

func TestAFailedSpendLeavesTheKeyUsable(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 10)
	in := spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 25, Game: app.Game, IdempotencyKey: "key-retry-later"}
	_, err := spends.Make(ctx, in)
	tests.WantStatus(t, err, http.StatusBadRequest)
	_, err = ledger.Credit(ctx, player, 20, "admin", ledger.Options{})
	tests.NoErr(t, err)
	r, err := spends.Make(ctx, in)
	tests.NoErr(t, err)
	tests.Equal(t, r.Gems, 5)
	tests.Equal(t, r.Replayed, false)
}

func TestAPlayerWhoNeverConnectedCannotBeCharged(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreatePlayer(t, ctx, 100)
	_, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 1, Game: app.Game, IdempotencyKey: "key-no-connection"})
	tests.WantStatus(t, err, http.StatusForbidden)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 100)
}

func TestAnotherAppCannotSpendForAGameItDoesNotOwn(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	other := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, other.AppID, 100)
	_, err := spends.Make(ctx, spends.Spend{AppID: other.AppID, PlayerID: player, Amount: 1, Game: app.Game, IdempotencyKey: "key-foreign"})
	tests.WantStatus(t, err, http.StatusForbidden)
}

func TestParallelSpendsOfAnUnverifiedAppStayUnderTheDailyCap(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3, tests.AppOptions{Unverified: true})
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 500)
	out := tests.Burst(10, func(i int) (spends.Result, error) {
		return spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 3, Game: app.Game, IdempotencyKey: "cap-key-" + string(rune('a'+i))})
	})
	tests.Equal(t, len(out.OK), economy.UnverifiedDailySpendCap/3)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusBadRequest), true)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 500-len(out.OK)*3)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), 500-len(out.OK)*3)
}

func TestARefundFreesRoomUnderTheCapAndVerifiedAppsHaveNoCap(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3, tests.AppOptions{Unverified: true})
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 500)
	full, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: economy.UnverifiedDailySpendCap, Game: app.Game, IdempotencyKey: "cap-full"})
	tests.NoErr(t, err)
	_, err = spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 1, Game: app.Game, IdempotencyKey: "cap-over"})
	tests.WantStatus(t, err, http.StatusBadRequest)
	_, err = spends.Refund(ctx, app.AppID, full.SpendID)
	tests.NoErr(t, err)
	r, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 1, Game: app.Game, IdempotencyKey: "cap-after-refund"})
	tests.NoErr(t, err)
	tests.Equal(t, r.Replayed, false)

	verified := tests.CreateAppWithGame(t, ctx, 3)
	rich := tests.CreateConnectedPlayer(t, ctx, verified.AppID, 500)
	r, err = spends.Make(ctx, spends.Spend{AppID: verified.AppID, PlayerID: rich, Amount: 100, Game: verified.Game, IdempotencyKey: "no-cap"})
	tests.NoErr(t, err)
	tests.Equal(t, r.Gems, 400)
}

func TestParallelRefundsCreditOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 100)
	spent, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 40, Game: app.Game, IdempotencyKey: "key-refund"})
	tests.NoErr(t, err)
	out := tests.Burst(10, func(int) (int, error) { return spends.Refund(ctx, app.AppID, spent.SpendID) })
	tests.Equal(t, len(out.OK), 1)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusBadRequest), true)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 100)
	tests.Equal(t, tests.LedgerSum(t, ctx, player), 100)
}

func TestOnlyTheSpendingAppCanRefund(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	other := tests.CreateAppWithGame(t, ctx, 3)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 100)
	spent, err := spends.Make(ctx, spends.Spend{AppID: app.AppID, PlayerID: player, Amount: 40, Game: app.Game, IdempotencyKey: "key-refund-2"})
	tests.NoErr(t, err)
	_, err = spends.Refund(ctx, other.AppID, spent.SpendID)
	tests.WantStatus(t, err, http.StatusForbidden)
}
