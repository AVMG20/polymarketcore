package feature_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/ledger"
	"app/readmodel"
	"app/tests"
)

// backdate moves the rows just written to time on Amsterdam day (rows are written oldest first).
func backdate(t *testing.T, ctx context.Context, userID, day, at string) {
	t.Helper()
	_, err := db.Exec(ctx, `update gem_transactions set created_at = (?::text)::timestamp at time zone 'Europe/Amsterdam'
		where user_id = ? and created_at > now() - interval '10 minutes'`, day+" "+at, userID)
	tests.NoErr(t, err)
}

type historyPlayer struct {
	ID, AppID, Game string
}

// playerWithHistory has a known history: welcome 40 days ago, then claims, a bounty, spends and a refund.
func playerWithHistory(t *testing.T, ctx context.Context, today string) historyPlayer {
	t.Helper()
	id := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1)
	credit := func(n int, category string, o ledger.Options) func() error {
		return func() error { _, err := ledger.Credit(ctx, id, n, category, o); return err }
	}
	debit := func(n int, category string, o ledger.Options) func() error {
		return func() error { _, err := ledger.Debit(ctx, id, n, category, o); return err }
	}
	moves := []struct {
		day int
		run func() error
		at  string
	}{
		{-40, credit(50, "welcome", ledger.Options{}), ""},
		{-10, credit(10, "daily", ledger.Options{}), ""},
		{-3, credit(20, "daily", ledger.Options{}), "10:00"},
		{-3, credit(15, app.Game, ledger.Options{AppID: app.AppID}), "11:00"},
		{-2, debit(30, app.Game, ledger.Options{AppID: app.AppID}), "10:00"},
		{-2, credit(5, app.Game, ledger.Options{AppID: app.AppID, Refund: true}), "11:00"},
		{-1, debit(8, app.Game, ledger.Options{AppID: app.AppID}), ""},
		// 00:30 in Amsterdam is still yesterday in UTC: it belongs to today.
		{0, credit(10, "daily", ledger.Options{}), "00:30"},
	}
	for _, m := range moves {
		tests.NoErr(t, m.run())
		at := m.at
		if at == "" {
			at = "12:00"
		}
		backdate(t, ctx, id, economy.AddDays(today, m.day), at)
	}

	return historyPlayer{ID: id, AppID: app.AppID, Game: app.Game}
}

func gemText(s string) *string { return &s }

func TestGemStatsBucketAWeekByAmsterdamDayWithTheClosingBalance(t *testing.T) {
	ctx := tests.New(t).Context()
	today := economy.Day(time.Now())
	p := playerWithHistory(t, ctx, today)
	stats, err := readmodel.Stats(ctx, p.ID, "7d", today)
	tests.NoErr(t, err)
	tests.Equal(t, stats.Range, "7d")
	tests.Equal(t, stats.From, economy.AddDays(today, -6))
	tests.Equal(t, stats.To, today)
	tests.Equal(t, stats.Bucket, "day")
	tests.Equal(t, stats.Balance, 72)
	tests.Equal(t, stats.StartBalance, 60)
	tests.Equal(t, stats.Totals, readmodel.GemTotals{In: 50, Out: 38, Net: 12, Moves: 6})
	tests.Equal(t, len(stats.Buckets), 7)
	byDay := map[string]readmodel.GemBucket{}
	for i, b := range stats.Buckets {
		tests.Equal(t, b.Day, economy.AddDays(today, i-6))
		byDay[b.Day] = b
	}
	tests.Equal(t, byDay[economy.AddDays(today, -3)], readmodel.GemBucket{Day: economy.AddDays(today, -3), In: 35, Out: 0, Net: 35, Moves: 2, Balance: 95})
	tests.Equal(t, byDay[economy.AddDays(today, -2)], readmodel.GemBucket{Day: economy.AddDays(today, -2), In: 5, Out: 30, Net: -25, Moves: 2, Balance: 70})
	d1 := byDay[economy.AddDays(today, -1)]
	tests.Equal(t, [3]int{d1.In, d1.Out, d1.Balance}, [3]int{0, 8, 62})
	d0 := byDay[today]
	tests.Equal(t, [3]int{d0.In, d0.Out, d0.Balance}, [3]int{10, 0, 72})
	d6 := byDay[economy.AddDays(today, -6)]
	tests.Equal(t, [4]int{d6.In, d6.Out, d6.Moves, d6.Balance}, [4]int{0, 0, 0, 60})
	tests.Equal(t, stats.Buckets[6].Balance, tests.GemsOf(t, ctx, p.ID))

	want := []readmodel.GemSource{
		{Kind: "spend", Direction: "out", Game: gemText(p.Game), GameName: gemText("Test game"), Amount: 38, Moves: 2},
		{Kind: "daily", Direction: "in", Amount: 30, Moves: 2},
		{Kind: "bounty", Direction: "in", Amount: 15, Moves: 1},
		{Kind: "refund", Direction: "in", Amount: 5, Moves: 1},
	}
	tests.Equal(t, len(stats.Sources), len(want))
	for i, s := range stats.Sources {
		w := want[i]
		same := s.Kind == w.Kind && s.Direction == w.Direction && s.Amount == w.Amount && s.Moves == w.Moves &&
			equalPtr(s.Game, w.Game) && equalPtr(s.GameName, w.GameName)
		if !same {
			t.Fatalf("source %d: got %+v, want %+v", i, s, w)
		}
	}
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

func TestAllTimeGemStatsStartAtTheFirstMoveAndWiderRangesIncludeOlderRows(t *testing.T) {
	ctx := tests.New(t).Context()
	today := economy.Day(time.Now())
	p := playerWithHistory(t, ctx, today)
	all, err := readmodel.Stats(ctx, p.ID, "all", today)
	tests.NoErr(t, err)
	tests.Equal(t, all.From, economy.AddDays(today, -40))
	tests.Equal(t, all.Bucket, "day")
	tests.Equal(t, all.StartBalance, 0)
	tests.Equal(t, len(all.Buckets), 41)
	tests.Equal(t, all.Totals, readmodel.GemTotals{In: 110, Out: 38, Net: 72, Moves: 8})
	month, err := readmodel.Stats(ctx, p.ID, "30d", today)
	tests.NoErr(t, err)
	tests.Equal(t, month.StartBalance, 50)
	tests.Equal(t, month.Totals, readmodel.GemTotals{In: 60, Out: 38, Net: 22, Moves: 7})
	tests.Equal(t, len(month.Buckets), 30)
}

func TestLongAllTimeGemStatsBucketByWeekAndAnEmptyLedgerHasOneDay(t *testing.T) {
	ctx := tests.New(t).Context()
	today := economy.Day(time.Now())
	id := tests.CreatePlayer(t, ctx, 0)
	_, err := ledger.Credit(ctx, id, 7, "admin", ledger.Options{})
	tests.NoErr(t, err)
	backdate(t, ctx, id, economy.AddDays(today, -200), "12:00")
	all, err := readmodel.Stats(ctx, id, "all", today)
	tests.NoErr(t, err)
	tests.Equal(t, all.Bucket, "week")
	in := 0
	for _, b := range all.Buckets {
		day, err := time.Parse(time.DateOnly, b.Day)
		tests.NoErr(t, err)
		tests.Equal(t, day.Weekday(), time.Monday, b.Day)
		in += b.In
	}
	tests.Equal(t, in, 7)
	tests.Equal(t, all.Buckets[len(all.Buckets)-1].Balance, 7)

	empty, err := readmodel.Stats(ctx, tests.CreatePlayer(t, ctx, 0), "all", today)
	tests.NoErr(t, err)
	tests.Equal(t, empty.From, today)
	tests.Equal(t, empty.Balance, 0)
	tests.Equal(t, empty.Totals, readmodel.GemTotals{})
	if empty.Sources == nil || len(empty.Sources) != 0 {
		t.Fatalf("want sources [], got %#v", empty.Sources)
	}
	if !slices.Equal(empty.Buckets, []readmodel.GemBucket{{Day: today}}) {
		t.Fatalf("got buckets %+v", empty.Buckets)
	}
}

func TestGemStatsRefuseAnUnknownPlayer(t *testing.T) {
	ctx := tests.New(t).Context()
	_, err := readmodel.Stats(ctx, "nobody", "7d", economy.Day(time.Now()))
	tests.WantStatus(t, err, http.StatusNotFound)
}

func TestGemHistoryFiltersByDirectionKindGameAndRange(t *testing.T) {
	ctx := tests.New(t).Context()
	today := economy.Day(time.Now())
	p := playerWithHistory(t, ctx, today)
	amounts := func(f readmodel.HistoryFilter) []int {
		f.Today = today
		h, err := readmodel.History(ctx, p.ID, f)
		tests.NoErr(t, err)
		out := []int{}
		for _, item := range h.Items {
			out = append(out, item.Amount)
		}

		return out
	}
	for _, c := range []struct {
		f    readmodel.HistoryFilter
		want []int
	}{
		{readmodel.HistoryFilter{}, []int{10, -8, 5, -30, 15, 20, 10, 50}},
		{readmodel.HistoryFilter{Dir: "out"}, []int{-8, -30}},
		{readmodel.HistoryFilter{Dir: "in", Range: "7d"}, []int{10, 5, 15, 20}},
		{readmodel.HistoryFilter{Kind: "daily"}, []int{10, 20, 10}},
		{readmodel.HistoryFilter{Kind: "spend", Game: p.Game}, []int{-8, -30}},
		{readmodel.HistoryFilter{Game: p.Game, Dir: "in"}, []int{5, 15}},
	} {
		if got := amounts(c.f); !slices.Equal(got, c.want) {
			t.Fatalf("%+v: got %v, want %v", c.f, got, c.want)
		}
	}
	res, err := readmodel.History(ctx, p.ID, readmodel.HistoryFilter{Kind: "spend"})
	tests.NoErr(t, err)
	tests.Equal(t, res.Total, 2)
	tests.Equal(t, res.Items[0].Kind, "spend")
	tests.Equal(t, *res.Items[0].Game, p.Game)
	tests.Equal(t, *res.Items[0].GameName, "Test game")
}

func TestGemHistoryLoadsMoreAfterARowWithoutRepeats(t *testing.T) {
	ctx := tests.New(t).Context()
	p := playerWithHistory(t, ctx, economy.Day(time.Now()))
	first, err := readmodel.History(ctx, p.ID, readmodel.HistoryFilter{PageSize: 3})
	tests.NoErr(t, err)
	next, err := readmodel.History(ctx, p.ID, readmodel.HistoryFilter{PageSize: 3, Before: first.Items[len(first.Items)-1].ID})
	tests.NoErr(t, err)
	last, err := readmodel.History(ctx, p.ID, readmodel.HistoryFilter{PageSize: 3, Before: next.Items[len(next.Items)-1].ID})
	tests.NoErr(t, err)
	seen := map[string]bool{}
	count := 0
	for _, page := range [][]readmodel.GemHistoryItem{first.Items, next.Items, last.Items} {
		for _, item := range page {
			seen[item.ID] = true
			count++
		}
	}
	tests.Equal(t, count, 8)
	tests.Equal(t, len(seen), 8)
	tests.Equal(t, first.Total, 8)
	none, err := readmodel.History(ctx, p.ID, readmodel.HistoryFilter{Before: "not-a-row"})
	tests.NoErr(t, err)
	if none.Items == nil || len(none.Items) != 0 {
		t.Fatalf("want [], got %#v", none.Items)
	}
}
