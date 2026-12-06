package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"go.laravel.com/db"

	"app/economy"
	"app/stars"
	"app/tests"
)

func setStars(ctx context.Context, appID, player, game string, level int, seq int64) (stars.Result, error) {
	return stars.Apply(ctx, stars.Set{AppID: appID, PlayerID: player, Game: game, Stars: level, Seq: seq})
}

func mustSet(t *testing.T, ctx context.Context, appID, player, game string, level int, seq int64) stars.Result {
	t.Helper()
	r, err := setStars(ctx, appID, player, game, level, seq)
	tests.NoErr(t, err)

	return r
}

func countStars(t *testing.T, ctx context.Context, player string) int {
	t.Helper()
	n, err := stars.Count(ctx, player)
	tests.NoErr(t, err)

	return n
}

func TestStarSetIgnoresASeqNotAboveTheStoredOne(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	r := mustSet(t, ctx, app.AppID, player, app.Game, 3, 20)
	tests.Equal(t, r.Applied, true)
	tests.Equal(t, r.Stars, 3)
	r = mustSet(t, ctx, app.AppID, player, app.Game, 1, 10)
	tests.Equal(t, r.Applied, false)
	tests.Equal(t, r.Stars, 3)
	tests.Equal(t, r.Best, 3)
	tests.Equal(t, r.Bounty, 0)
	r = mustSet(t, ctx, app.AppID, player, app.Game, 1, 20)
	tests.Equal(t, r.Applied, false)
	tests.Equal(t, r.Stars, 3)
	r = mustSet(t, ctx, app.AppID, player, app.Game, 1, 21)
	tests.Equal(t, r.Applied, true)
	tests.Equal(t, r.Stars, 1)
	tests.Equal(t, r.Best, 3)
}

func TestParallelStarSetsSettleOnTheHighestSeq(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 10)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	// seq i + 1 sets levels[i]; seq 10 (level 6) must win whatever order they land in.
	levels := []int{4, 9, 2, 7, 1, 8, 3, 10, 5, 6}
	out := tests.Burst(10, func(i int) (stars.Result, error) {
		return setStars(ctx, app.AppID, player, app.Game, levels[i], int64(i+1))
	})
	tests.Equal(t, len(out.Failed), 0)
	final := mustSet(t, ctx, app.AppID, player, app.Game, 0, 1)
	tests.Equal(t, final.Applied, false)
	tests.Equal(t, final.Stars, 6)
	// Best is the highest level among the sets that applied, so at least the final one.
	if final.Best < 6 {
		t.Fatalf("best %d, want >= 6", final.Best)
	}
	tests.Equal(t, countStars(t, ctx, player), 6)
}

func TestStarBountiesPayOnlyNewPersonalBests(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	tests.Equal(t, mustSet(t, ctx, app.AppID, player, app.Game, 3, 1).Bounty, economy.BountyForLevels(0, 3))
	r := mustSet(t, ctx, app.AppID, player, app.Game, 0, 2)
	tests.Equal(t, r, stars.Result{Applied: true, Stars: 0, Best: 3, Bounty: 0, Total: 0, Title: r.Title})
	r = mustSet(t, ctx, app.AppID, player, app.Game, 3, 3)
	tests.Equal(t, r.Bounty, 0)
	tests.Equal(t, r.Stars, 3)
	tests.Equal(t, mustSet(t, ctx, app.AppID, player, app.Game, 4, 4).Bounty, economy.BountyForLevels(3, 4))
	tests.Equal(t, tests.GemsOf(t, ctx, player), economy.BountyForLevels(0, 4))
	tests.Equal(t, tests.LedgerSum(t, ctx, player), economy.BountyForLevels(0, 4))
}

func TestABestResetBelowThePaidLevelNeverPaysThoseLevelsAgain(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 10)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	mustSet(t, ctx, app.AppID, player, app.Game, 5, 1)
	mustSet(t, ctx, app.AppID, player, app.Game, 2, 2)
	// What migration 0010 did for the casino: the old best follows the current level, paid_best stays.
	_, err := db.Exec(ctx, `update player_stars set best_stars = 2 where user_id = ? and game = ?`, player, app.Game)
	tests.NoErr(t, err)
	r := mustSet(t, ctx, app.AppID, player, app.Game, 5, 3)
	tests.Equal(t, r.Bounty, 0)
	tests.Equal(t, r.Stars, 5)
	tests.Equal(t, r.Best, 5)
	r = mustSet(t, ctx, app.AppID, player, app.Game, 7, 4)
	tests.Equal(t, r.Bounty, economy.BountyForLevels(5, 7))
	tests.Equal(t, r.Best, 7)
	tests.Equal(t, tests.GemsOf(t, ctx, player), economy.BountyForLevels(0, 7))
	tests.Equal(t, tests.LedgerSum(t, ctx, player), economy.BountyForLevels(0, 7))
}

func TestParallelStarSetsReachingANewBestPayOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	out := tests.Burst(10, func(i int) (stars.Result, error) {
		return setStars(ctx, app.AppID, player, app.Game, 5, int64(100+i))
	})
	tests.Equal(t, len(out.Failed), 0)
	paid := 0
	for _, r := range out.OK {
		paid += r.Bounty
	}
	tests.Equal(t, paid, economy.BountyForLevels(0, 5))
	tests.Equal(t, tests.GemsOf(t, ctx, player), economy.BountyForLevels(0, 5))
}

func TestStarSetsRefuseLevelsAboveTheDeclaredStarsAndStrangers(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	connected := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	stranger := tests.CreatePlayer(t, ctx, 0)
	_, err := setStars(ctx, app.AppID, connected, app.Game, 4, 1)
	tests.WantStatus(t, err, http.StatusBadRequest)
	_, err = setStars(ctx, app.AppID, stranger, app.Game, 1, 1)
	tests.WantStatus(t, err, http.StatusForbidden)
	other := tests.CreateAppWithGame(t, ctx, 3)
	_, err = setStars(ctx, other.AppID, connected, app.Game, 1, 1)
	tests.WantStatus(t, err, http.StatusForbidden)
}

func TestRapidStarChangesCollapseIntoOneFeedEvent(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5)
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	for i, level := range []int{2, 4, 3} {
		mustSet(t, ctx, app.AppID, player, app.Game, level, int64(i+1))
	}
	payloads, err := db.Select[string](ctx, `select payload::text from activity_events where user_id = ? and type = 'star'`, player)
	tests.NoErr(t, err)
	tests.Equal(t, len(payloads), 1)
	var payload struct {
		From      int    `json:"from"`
		Stars     int    `json:"stars"`
		Direction string `json:"direction"`
	}
	tests.NoErr(t, json.Unmarshal([]byte(payloads[0]), &payload))
	tests.Equal(t, payload.From, 0)
	tests.Equal(t, payload.Stars, 3)
	tests.Equal(t, payload.Direction, "up")
	mustSet(t, ctx, app.AppID, player, app.Game, 0, 10)
	left, err := db.SelectOne[int](ctx, `select count(*)::int from activity_events where user_id = ? and type = 'star'`, player)
	tests.NoErr(t, err)
	tests.Equal(t, left, 0)
}

func TestUnverifiedAppsStoreLevelsButPayAndCountNothing(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5, tests.AppOptions{Unverified: true})
	player := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	r := mustSet(t, ctx, app.AppID, player, app.Game, 4, 1)
	tests.Equal(t, r.Applied, true)
	tests.Equal(t, r.Stars, 4)
	tests.Equal(t, r.Best, 4)
	tests.Equal(t, r.Bounty, 0)
	tests.Equal(t, r.Total, 0)
	tests.Equal(t, tests.GemsOf(t, ctx, player), 0)
	tests.Equal(t, countStars(t, ctx, player), 0)
}

func TestParallelVerificationsPayOutstandingBestsOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 5, tests.AppOptions{Unverified: true})
	a := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	b := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	mustSet(t, ctx, app.AppID, a, app.Game, 5, 1)
	mustSet(t, ctx, app.AppID, a, app.Game, 2, 2)
	mustSet(t, ctx, app.AppID, b, app.Game, 3, 1)

	out := tests.Burst(10, func(int) (stars.Paid, error) { return stars.Verify(ctx, app.AppID) })
	tests.Equal(t, len(out.Failed), 0)
	paid := 0
	for _, r := range out.OK {
		paid += r.Gems
	}
	tests.Equal(t, paid, economy.BountyForLevels(0, 5)+economy.BountyForLevels(0, 3))
	tests.Equal(t, tests.GemsOf(t, ctx, a), economy.BountyForLevels(0, 5))
	tests.Equal(t, tests.GemsOf(t, ctx, b), economy.BountyForLevels(0, 3))
	tests.Equal(t, tests.LedgerSum(t, ctx, a), economy.BountyForLevels(0, 5))
	// Totals use current levels, not bests.
	tests.Equal(t, countStars(t, ctx, a), 2)
	tests.Equal(t, countStars(t, ctx, b), 3)
	again, err := stars.Verify(ctx, app.AppID)
	tests.NoErr(t, err)
	tests.Equal(t, again.Gems, 0)
}

func TestDraftsAndDisabledAppsDoNotCountOrPay(t *testing.T) {
	ctx := tests.New(t).Context()
	draft := tests.CreateAppWithGame(t, ctx, 3, tests.AppOptions{Visibility: "draft"})
	player := tests.CreateConnectedPlayer(t, ctx, draft.AppID, 0)
	r := mustSet(t, ctx, draft.AppID, player, draft.Game, 3, 1)
	tests.Equal(t, r.Bounty, 0)
	tests.Equal(t, r.Total, 0)

	live := tests.CreateAppWithGame(t, ctx, 3)
	tests.CreateConnectedPlayer(t, ctx, live.AppID, 0)
	p2 := tests.CreateConnectedPlayer(t, ctx, live.AppID, 0)
	mustSet(t, ctx, live.AppID, p2, live.Game, 2, 1)
	tests.Equal(t, countStars(t, ctx, p2), 2)
	_, err := db.Exec(ctx, `update apps set status = 'disabled' where id = ?`, live.AppID)
	tests.NoErr(t, err)
	tests.Equal(t, countStars(t, ctx, p2), 0)
}
