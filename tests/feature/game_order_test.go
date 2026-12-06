package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/models"
	"app/readmodel"
	"app/requests"
	"app/stars"
	"app/tests"
)

func gameOrderOf(t *testing.T, ctx context.Context, id string) []string {
	t.Helper()
	order, err := db.SelectOne[models.TextArray](ctx, `select game_order from "user" where id = ?`, id)
	tests.NoErr(t, err)

	return order
}

func wantOrder(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) || (want != nil && got == nil) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestGameOrderSavesDedupedAndClearsWithAnEmptyList(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := tests.CreatePlayer(t, ctx, 0)
	as := tests.ActingAs(t, client, id)
	a := tests.CreateAppWithGame(t, ctx, 1)
	b := tests.CreateAppWithGame(t, ctx, 1)
	wantOrder(t, gameOrderOf(t, ctx, id), nil)
	as.PutJSON("/api/me/game-order", map[string]any{"order": []string{b.Game, a.Game, b.Game}}).AssertOK().
		AssertExactJSON(map[string]any{"order": []string{b.Game, a.Game}})
	wantOrder(t, gameOrderOf(t, ctx, id), []string{b.Game, a.Game})
	as.PutJSON("/api/me/game-order", map[string]any{"order": []string{}}).AssertOK().AssertExactJSON(map[string]any{"order": []string{}})
	wantOrder(t, gameOrderOf(t, ctx, id), nil)
}

func TestGameOrderRefusesUnknownGamesAndDraftsTheViewerCannotSee(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := tests.CreatePlayer(t, ctx, 0)
	owner := tests.CreatePlayer(t, ctx, 0)
	pub := tests.CreateAppWithGame(t, ctx, 1)
	draft := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{Visibility: "draft", OwnerUserID: owner})
	as := tests.ActingAs(t, client, id)
	as.PutJSON("/api/me/game-order", map[string]any{"order": []string{pub.Game}}).AssertOK()

	as.PutJSON("/api/me/game-order", map[string]any{"order": []string{pub.Game, "no-such-game"}}).AssertStatus(http.StatusBadRequest).
		AssertJSONPath("statusMessage", "order: unknown game no-such-game")
	as.PutJSON("/api/me/game-order", map[string]any{"order": []string{draft.Game}}).AssertStatus(http.StatusBadRequest)
	wantOrder(t, gameOrderOf(t, ctx, id), []string{pub.Game})

	tests.ActingAs(t, client, owner).PutJSON("/api/me/game-order", map[string]any{"order": []string{draft.Game, pub.Game}}).AssertOK().
		AssertExactJSON(map[string]any{"order": []string{draft.Game, pub.Game}})
	admin := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set role = 'admin' where id = ?`, admin)
	tests.NoErr(t, err)
	tests.ActingAs(t, client, admin).PutJSON("/api/me/game-order", map[string]any{"order": []string{draft.Game}}).AssertOK().
		AssertExactJSON(map[string]any{"order": []string{draft.Game}})
}

func TestGameOrderValidatesTheBodyShapeAndTheCap(t *testing.T) {
	tooMany := make([]any, requests.GameOrderMax+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("g-%d", i)
	}
	for _, c := range []struct {
		body any
		ok   bool
	}{
		{map[string]any{"order": []any{"ok-slug"}}, true},
		{map[string]any{"order": "ok-slug"}, false},
		{map[string]any{}, false},
		{map[string]any{"order": []any{"Bad Slug"}}, false},
		{map[string]any{"order": []any{float64(1)}}, false},
		{map[string]any{"order": tooMany}, false},
	} {
		_, err := requests.ParseGameOrder(c.body)
		tests.Equal(t, err == nil, c.ok, fmt.Sprint(c.body))
	}
}

func TestParallelGameOrderSavesLeaveExactlyOneOfThem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := tests.CreatePlayer(t, ctx, 0)
	slugs := make([]string, 4)
	for i := range slugs {
		slugs[i] = tests.CreateAppWithGame(t, ctx, 0).Game
	}
	orders := make([][]string, 12)
	for i := range orders {
		orders[i] = append(slices.Clone(slugs[i%4:]), slugs[:i%4]...)
	}
	as := tests.ActingAs(t, client, id)
	out := tests.Burst(len(orders), func(i int) (int, error) {
		res := as.PutJSON("/api/me/game-order", map[string]any{"order": orders[i]})
		if res.Status != http.StatusOK {
			return 0, fmt.Errorf("status %d: %s", res.Status, res.Body)
		}

		return res.Status, nil
	})
	tests.Equal(t, len(out.Failed), 0)
	tests.Equal(t, len(out.OK), len(orders))
	saved := strings.Join(gameOrderOf(t, ctx, id), ",")
	found := false
	for _, o := range orders {
		if strings.Join(o, ",") == saved {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved order %s is none of the sent ones", saved)
	}
}

func TestGameOrderOnlyTouchesTheViewer(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := tests.CreatePlayer(t, ctx, 0)
	other := tests.CreatePlayer(t, ctx, 0)
	g := tests.CreateAppWithGame(t, ctx, 0)
	tests.ActingAs(t, client, id).PutJSON("/api/me/game-order", map[string]any{"order": []string{g.Game}}).AssertOK()
	wantOrder(t, gameOrderOf(t, ctx, other), nil)
}

func TestTheGamesListCarriesCreatedAtAndThePlayersHoldingAStar(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	p1 := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	p2 := tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	tests.CreateConnectedPlayer(t, ctx, app.AppID, 0)
	_, err := stars.Apply(ctx, stars.Set{AppID: app.AppID, PlayerID: p1, Game: app.Game, Stars: 1, Seq: 1})
	tests.NoErr(t, err)
	_, err = stars.Apply(ctx, stars.Set{AppID: app.AppID, PlayerID: p2, Game: app.Game, Stars: 3, Seq: 1})
	tests.NoErr(t, err)
	games, err := readmodel.Games(ctx, nil, readmodel.GameFilter{Slug: app.Game})
	tests.NoErr(t, err)
	tests.Equal(t, len(games), 1)
	tests.Equal(t, games[0].Players, 2)
	if time.Since(games[0].CreatedAt.Time) > time.Minute {
		t.Fatalf("createdAt %v is not recent", games[0].CreatedAt)
	}
}
