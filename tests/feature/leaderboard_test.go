package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"

	"app/readmodel"
	"app/registry"
	"app/services"
	"app/stars"
	"app/tests"
)

func TestLeaderboardListsEveryPlayerMostStarsFirst(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	ranked := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	idle := tests.CreatePlayer(t, ctx, 0)
	_, err := stars.Apply(ctx, stars.Set{AppID: app.AppID, PlayerID: ranked, Game: app.Game, Stars: 2, Seq: 1})
	tests.NoErr(t, err)

	board, err := readmodel.Ranking(ctx, idle, 200, 0)
	tests.NoErr(t, err)
	if board.Me == nil {
		t.Fatal("me missing")
	}
	tests.Equal(t, board.Me.ID, idle)
	tests.Equal(t, board.Me.Stars, 0)
	ids := []string{}
	rankedRank := 0
	for _, e := range board.Entries {
		ids = append(ids, e.ID)
		if e.ID == ranked {
			rankedRank = e.Rank
		}
	}
	if board.Me.Rank <= rankedRank {
		t.Fatalf("idle rank %d not after ranked %d", board.Me.Rank, rankedRank)
	}
	if slices.Contains(ids, idle) && slices.Index(ids, ranked) >= slices.Index(ids, idle) {
		t.Fatal("ranked player listed after the idle one")
	}
	for i := 1; i < len(board.Entries); i++ {
		if board.Entries[i].Stars > board.Entries[i-1].Stars {
			t.Fatalf("entries not sorted by stars at %d", i)
		}
	}
}

func TestLeaderboardMadeGamesAreOnlyListedCountedGames(t *testing.T) {
	ctx := tests.New(t).Context()
	maker := tests.CreatePlayer(t, ctx, 0)
	pub := tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: maker, Visibility: "public"})
	tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: maker, Visibility: "draft"})
	tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: maker, Visibility: "public", Unverified: true})
	disabled := tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: maker, Visibility: "public"})
	_, err := db.Exec(ctx, `update apps set status = 'disabled' where id = ?`, disabled.AppID)
	tests.NoErr(t, err)
	retired := tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: maker, Visibility: "public"})
	_, err = registry.ApplyManifest(ctx, retired.AppID, registry.Manifest{Games: []registry.ManifestGame{}})
	tests.NoErr(t, err)

	board, err := readmodel.Ranking(ctx, maker, 1, 0)
	tests.NoErr(t, err)
	if board.Me == nil {
		t.Fatal("me missing")
	}
	slugs := []string{}
	for _, g := range board.Me.MadeGames {
		slugs = append(slugs, g.Slug)
	}
	if !slices.Equal(slugs, []string{pub.Game}) {
		t.Fatalf("made games %v, want [%s]", slugs, pub.Game)
	}
}

func TestAdminPlayerListSearchesByEmail(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 5)
	isAdmin := services.From(ctx).IsAdminEmail
	found, err := readmodel.PlayersForAdmin(ctx, id, 10, 0, isAdmin)
	tests.NoErr(t, err)
	tests.Equal(t, len(found.Players), 1)
	tests.Equal(t, found.Players[0].ID, id)
	tests.Equal(t, found.Players[0].Gems, 5)
	tests.Equal(t, found.Players[0].Stars, 0)
	wild, err := readmodel.PlayersForAdmin(ctx, "%", 10, 0, isAdmin)
	tests.NoErr(t, err)
	tests.Equal(t, wild.Total, 0)
}
