package feature_test

import (
	"context"
	"slices"
	"testing"

	"go.laravel.com/db"

	"app/readmodel"
	"app/tests"
)

// popularOrder is the order the hub lists the given games in.
func popularOrder(t *testing.T, ctx context.Context, slugs ...string) []string {
	t.Helper()
	listed, err := readmodel.Games(ctx, nil, readmodel.GameFilter{})
	tests.NoErr(t, err)
	out := []string{}
	for _, g := range listed {
		if slices.Contains(slugs, g.Slug) {
			out = append(out, g.Slug)
		}
	}

	return out
}

// settledGame is a game listed long ago, past the newcomer boost.
func settledGame(t *testing.T, ctx context.Context, options ...tests.AppOptions) tests.TestApp {
	t.Helper()
	app := tests.CreateAppWithGame(t, ctx, 1, options...)
	_, err := db.Exec(ctx, `update games set created_at = now() - interval '90 days' where slug = ?`, app.Game)
	tests.NoErr(t, err)
	_, err = db.Exec(ctx, `update apps set last_seen_at = now() where id = ?`, app.AppID)
	tests.NoErr(t, err)

	return app
}

func TestSeveralPlayersBeatOneMarathonPlayer(t *testing.T) {
	ctx := tests.New(t).Context()
	marathon, shared := settledGame(t, ctx), settledGame(t, ctx)
	play(t, ctx, marathon.Game, tests.CreatePlayer(t, ctx, 0), 10*3600, 2)
	for range 4 {
		play(t, ctx, shared.Game, tests.CreatePlayer(t, ctx, 0), 20*60, 2)
	}
	tests.Equal(t, popularOrder(t, ctx, marathon.Game, shared.Game)[0], shared.Game)
}

func TestRecentPlayBeatsOldPlayAndReturningBeatsOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	past, now, loyal := settledGame(t, ctx), settledGame(t, ctx), settledGame(t, ctx)
	player := tests.CreatePlayer(t, ctx, 0)
	play(t, ctx, past.Game, player, 3600, 20*24)
	play(t, ctx, now.Game, player, 3600, 30)
	for day := range 4 {
		play(t, ctx, loyal.Game, player, 3600, float64(30+day*24))
	}
	order := popularOrder(t, ctx, past.Game, now.Game, loyal.Game)
	tests.Equal(t, slices.Equal(order, []string{loyal.Game, now.Game, past.Game}), true, "loyal, now, past")
}

func TestTheMakersOwnPlayDoesNotCount(t *testing.T) {
	ctx := tests.New(t).Context()
	maker := tests.CreatePlayer(t, ctx, 0)
	own, other := settledGame(t, ctx, tests.AppOptions{OwnerUserID: maker}), settledGame(t, ctx)
	for day := range 5 {
		play(t, ctx, own.Game, maker, 3*3600, float64(1+day*24))
	}
	play(t, ctx, other.Game, maker, 10*60, 24)
	tests.Equal(t, popularOrder(t, ctx, own.Game, other.Game)[0], other.Game)
}

func TestGamesTellWhenTheViewerLastPlayed(t *testing.T) {
	ctx := tests.New(t).Context()
	app := settledGame(t, ctx)
	player, other := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	play(t, ctx, app.Game, player, 60, 5)
	for viewer, want := range map[string]bool{player: true, other: false} {
		list, err := readmodel.Games(ctx, &readmodel.Viewer{ID: viewer}, readmodel.GameFilter{Slug: app.Game})
		tests.NoErr(t, err)
		tests.Equal(t, list[0].PlayedAt != nil, want)
		tests.Equal(t, list[0].WeekPlayers, 1)
	}
}
