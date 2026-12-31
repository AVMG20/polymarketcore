package feature_test

import (
	"fmt"
	"net/http"
	"testing"

	"app/feedback"
	"app/readmodel"
	"app/registry"
	"app/tests"
)

func TestPlayersOpenReplyToAndCloseFeedback(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, player, other := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	path := "/api/games/" + app.Game + "/feedback"

	made := as(t, client, ctx, player).PostJSON(path, map[string]any{"kind": "bug", "title": "  It crashes ", "body": "On level 3"}).
		AssertStatus(http.StatusCreated).JSON[feedback.Detail]()
	tests.Equal(t, made.Title, "It crashes")
	tests.Equal(t, made.Post.Body, "On level 3")
	tests.Equal(t, made.Open && made.CanClose && made.Post.CanDelete && !made.Post.Maker, true, "the author's view")
	thread := path + "/" + made.Post.ID

	games, err := registry.OwnedGames(ctx, app.AppID, "")
	tests.NoErr(t, err)
	tests.Equal(t, games[0].OpenFeedback, 1, "open feedback on My games")

	seen := as(t, client, ctx, other).GetJSON(thread).AssertOK().JSON[feedback.Detail]()
	tests.Equal(t, seen.CanClose || seen.Post.CanDelete, false, "a stranger's rights")
	as(t, client, ctx, other).PatchJSON(thread, map[string]any{"open": false}).AssertForbidden()
	as(t, client, ctx, other).DeleteJSON(thread, nil).AssertForbidden()

	replied := as(t, client, ctx, maker).PostJSON(thread+"/replies", map[string]any{"body": "Fixed"}).AssertStatus(http.StatusCreated).JSON[feedback.Detail]()
	tests.Equal(t, replied.Replies[0].Maker, true, "maker badge")
	as(t, client, ctx, maker).DeleteJSON(thread, nil).AssertForbidden()
	as(t, client, ctx, player).DeleteJSON(thread+"/replies/"+replied.Replies[0].ID, nil).AssertForbidden()

	closed := as(t, client, ctx, maker).PatchJSON(thread, map[string]any{"open": false}).AssertOK().JSON[feedback.Detail]()
	tests.Equal(t, closed.Open, false)
	list := as(t, client, ctx, other).GetJSON(path).AssertOK().JSON[feedback.List]()
	tests.Equal(t, fmt.Sprint(len(list.Threads), list.Open, list.Closed), "0 0 1", "open list")
	list = as(t, client, ctx, other).GetJSON(path + "?status=closed").AssertOK().JSON[feedback.List]()
	tests.Equal(t, list.Threads[0].Replies, 1, "replies")

	as(t, client, ctx, maker).DeleteJSON(thread+"/replies/"+replied.Replies[0].ID, nil).AssertOK()
	as(t, client, ctx, player).DeleteJSON(thread, nil).AssertOK()
	as(t, client, ctx, player).GetJSON(thread).AssertNotFound()
}

func TestFeedbackOnAHiddenGameIsOnlyForWhoSeesTheGame(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner, stranger := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	hidden := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner, Visibility: "draft"})
	public := tests.CreateAppWithGame(t, ctx, 1)
	path := "/api/games/" + hidden.Game + "/feedback"
	body := map[string]any{"kind": "idea", "title": "More levels"}

	made := as(t, client, ctx, owner).PostJSON(path, body).AssertStatus(http.StatusCreated).JSON[feedback.Detail]()
	as(t, client, ctx, stranger).PostJSON(path, body).AssertNotFound()
	as(t, client, ctx, stranger).GetJSON(path).AssertNotFound()
	for _, game := range []string{hidden.Game, public.Game} {
		thread := "/api/games/" + game + "/feedback/" + made.Post.ID
		as(t, client, ctx, stranger).GetJSON(thread).AssertNotFound()
		as(t, client, ctx, stranger).PostJSON(thread+"/replies", map[string]any{"body": "Hi"}).AssertNotFound()
	}
	client.GetJSON(path).AssertUnauthorized()
}

func TestFeedbackIsCheckedAndRateLimited(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	app := tests.CreateAppWithGame(t, ctx, 1)
	player := as(t, client, ctx, tests.CreatePlayer(t, ctx, 0))
	path := "/api/games/" + app.Game + "/feedback"
	for _, body := range []map[string]any{
		{"kind": "rant", "title": "x"}, {"kind": "bug"}, {"kind": "bug", "title": "   "}, {"kind": "bug", "title": "a\x00b"},
	} {
		player.PostJSON(path, body).AssertStatus(http.StatusBadRequest)
	}
	for range 5 {
		player.PostJSON(path, map[string]any{"kind": "bug", "title": "x"}).AssertStatus(http.StatusCreated)
	}
	player.PostJSON(path, map[string]any{"kind": "bug", "title": "x"}).AssertStatus(http.StatusTooManyRequests)
}

func TestFeedbackPagesHoldEveryThreadOnce(t *testing.T) {
	ctx := tests.New(t).Context()
	player := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1)
	for i := range feedback.PageSize + 3 {
		_, err := feedback.Open(ctx, player, app.Game, feedback.NewThread{Kind: "idea", Title: fmt.Sprint(i)})
		tests.NoErr(t, err)
	}
	viewer := &readmodel.Viewer{ID: player}
	first, err := feedback.Threads(ctx, viewer, app.Game, true, "")
	tests.NoErr(t, err)
	tests.Equal(t, first.More, true)
	second, err := feedback.Threads(ctx, viewer, app.Game, true, first.Threads[len(first.Threads)-1].ID)
	tests.NoErr(t, err)
	tests.Equal(t, second.More, false)
	seen := map[string]bool{}
	for _, thread := range append(first.Threads, second.Threads...) {
		seen[thread.ID] = true
	}
	tests.Equal(t, len(seen), feedback.PageSize+3)
}
