package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/presence"
	"app/readmodel"
	"app/support/random"
	"app/tests"
)

func play(t *testing.T, ctx context.Context, game, userID string, activeSeconds int, hoursAgo float64) {
	t.Helper()
	started := time.Now().Add(-time.Duration(hoursAgo * float64(time.Hour)))
	_, err := db.Exec(ctx, `insert into play_sessions (id, game, user_id, started_at, ended_at, active_seconds) values (?, ?, ?, ?, ?, ?)`,
		random.ID(), game, userID, started, started.Add(time.Duration(activeSeconds)*time.Second), activeSeconds)
	tests.NoErr(t, err)
}

func TestPlaySessionUpsertsNeverLoseTimeAndDropUnknownGames(t *testing.T) {
	ctx := tests.New(t).Context()
	store := &readmodel.PlayStore{}
	app := tests.CreateAppWithGame(t, ctx, 1)
	userID := tests.CreatePlayer(t, ctx, 0)
	id := random.ID()
	started := time.Now().Truncate(time.Millisecond)
	row := func(active int, d time.Duration) presence.SessionRow {
		return presence.SessionRow{ID: id, Game: app.Game, UserID: userID, StartedAt: started, EndedAt: started.Add(d), ActiveSeconds: active}
	}
	tests.NoErr(t, store.SaveSessions(ctx, []presence.SessionRow{row(50, time.Minute)}))
	tests.NoErr(t, store.SaveSessions(ctx, []presence.SessionRow{row(20, 30*time.Second)})) // an older write landing late
	unknown := row(5, time.Second)
	unknown.ID, unknown.Game = random.ID(), "no-such-game-xyz"
	tests.NoErr(t, store.SaveSessions(ctx, []presence.SessionRow{unknown}))

	type saved struct {
		ActiveSeconds int
		StartedAt     time.Time
		EndedAt       time.Time
	}
	rows, err := db.Select[saved](ctx, `select active_seconds, started_at, ended_at from play_sessions where game = ?`, app.Game)
	tests.NoErr(t, err)
	tests.Equal(t, len(rows), 1)
	tests.Equal(t, rows[0].ActiveSeconds, 50)
	tests.Equal(t, rows[0].EndedAt.Sub(rows[0].StartedAt), time.Minute)
	n, err := db.SelectOne[int](ctx, `select count(*)::int from play_sessions where game = 'no-such-game-xyz'`)
	tests.NoErr(t, err)
	tests.Equal(t, n, 0)
}

func TestGameActivitySumsDaysPlayersAndPeak(t *testing.T) {
	ctx := tests.New(t).Context()
	store := &readmodel.PlayStore{}
	app := tests.CreateAppWithGame(t, ctx, 1)
	a, b := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	play(t, ctx, app.Game, a, 600, 1)
	play(t, ctx, app.Game, a, 300, 1)
	play(t, ctx, app.Game, b, 0, 1)
	today := economy.Day(time.Now())
	tests.NoErr(t, store.SavePeaks(ctx, []presence.PeakRow{{Game: app.Game, Day: today, Peak: 2}, {Game: app.Game, Day: today, Peak: 1}}))
	act, err := readmodel.GameActivity(ctx, app.Game, today)
	tests.NoErr(t, err)
	tests.Equal(t, len(act.Days), 30)
	tests.Equal(t, act.Days[0].Day, economy.AddDays(today, -29))
	tests.Equal(t, act.Totals, readmodel.ActivityTotals{Opens: 3, Players: 2, Seconds: 900, AvgSessionSeconds: 300, Peak: 2})
	sum := 0
	for _, d := range act.Days {
		sum += d.Seconds
	}
	tests.Equal(t, sum, 900)
	tests.Equal(t, act.Days[len(act.Days)-1].Peak, 2)
}

func TestGamesSortByPlayTimeAndTheBusiestListedOnesAreHot(t *testing.T) {
	ctx := tests.New(t).Context()
	busy := tests.CreateAppWithGame(t, ctx, 1)
	quiet := tests.CreateAppWithGame(t, ctx, 1)
	unverified := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{Unverified: true})
	players := []string{tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)}
	// The test DB keeps earlier runs' games: grow with the clock so this run's game always tops them.
	big := int(time.Now().Unix() - 1_700_000_000)
	for _, p := range players {
		play(t, ctx, busy.Game, p, big, 1)
		play(t, ctx, unverified.Game, p, big+1000, 1)
	}
	play(t, ctx, quiet.Game, players[0], 4000, 30) // over a day ago: never hot
	hot, err := readmodel.HotGames(ctx)
	tests.NoErr(t, err)
	tests.Equal(t, hot[busy.Game], true)
	tests.Equal(t, hot[quiet.Game], false)
	tests.Equal(t, hot[unverified.Game], false)

	listed, err := readmodel.Games(ctx, nil, readmodel.GameFilter{})
	tests.NoErr(t, err)
	bySlug := map[string]readmodel.GameSummary{}
	for _, g := range listed {
		bySlug[g.Slug] = g
	}
	tests.Equal(t, bySlug[busy.Game].PlaySeconds, big*3)
	tests.Equal(t, bySlug[busy.Game].Hot, true)
	tests.Equal(t, bySlug[quiet.Game].PlaySeconds, 4000)
	tests.Equal(t, bySlug[quiet.Game].Hot, false)

	detail, err := readmodel.Game(ctx, quiet.Game, nil)
	tests.NoErr(t, err)
	tests.Equal(t, detail.Game.Hot, false)
	tests.Equal(t, detail.Activity.Totals.Seconds, 4000)
}
