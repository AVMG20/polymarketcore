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

	as(t, client, ctx, player).PatchJSON(thread, map[string]any{"open": false, "outcome": "resolved"}).AssertForbidden()
	as(t, client, ctx, maker).PatchJSON(thread, map[string]any{"open": false, "outcome": "fixed"}).AssertBadRequest()
	closed := as(t, client, ctx, maker).PatchJSON(thread, map[string]any{"open": false, "outcome": "resolved", "note": " In today's update "}).
		AssertOK().JSON[feedback.Detail]()
	tests.Equal(t, closed.Open, false)
	tests.Equal(t, *closed.Closing.Outcome+" "+closed.Closing.Note+" "+closed.Closing.By.ID, "resolved In today's update "+maker)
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

func TestMeTooIsForOpenBugsOfOthersAndCountsOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	author, other := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1)
	path := func(kind string) string {
		id, err := feedback.Open(ctx, author, app.Game, feedback.NewThread{Kind: kind, Title: "x"})
		tests.NoErr(t, err)

		return "/api/games/" + app.Game + "/feedback/" + id
	}
	bug := path("bug")
	burst := tests.Burst(5, func(int) (bool, error) {
		as(t, client, ctx, other).PutJSON(bug+"/me-too", nil).AssertOK()

		return true, nil
	})
	tests.Equal(t, len(burst.Failed), 0, "failed")
	seen := as(t, client, ctx, other).GetJSON(bug).AssertOK().JSON[feedback.Detail]()
	tests.Equal(t, fmt.Sprint(seen.MeToos, seen.MeToo), "1 true")
	as(t, client, ctx, author).PutJSON(bug+"/me-too", nil).AssertBadRequest()
	as(t, client, ctx, other).PutJSON(path("idea")+"/me-too", nil).AssertBadRequest()
	seen = as(t, client, ctx, other).DeleteJSON(bug+"/me-too", nil).AssertOK().JSON[feedback.Detail]()
	tests.Equal(t, seen.MeToos, 0, "taken back")
}

func TestMyFeedbackIsWhatThePlayerOpenedOnEveryGame(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	player, other := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	first, second := tests.CreateAppWithGame(t, ctx, 1), tests.CreateAppWithGame(t, ctx, 1)
	open := func(author, game, title string) string {
		id, err := feedback.Open(ctx, author, game, feedback.NewThread{Kind: "bug", Title: title})
		tests.NoErr(t, err)

		return id
	}
	done := open(player, first.Game, "one")
	open(player, second.Game, "two")
	open(other, first.Game, "not mine")
	tests.NoErr(t, feedback.Close(ctx, other, done, "declined", ""))

	page := as(t, client, ctx, player).GetJSON("/api/me/feedback").AssertOK().JSON[feedback.Page]()
	tests.Equal(t, len(page.Threads), 2)
	tests.Equal(t, page.Threads[0].Title+" "+page.Threads[0].Game.Slug, "two "+second.Game)
	tests.Equal(t, page.Threads[1].Title+" "+*page.Threads[1].Outcome, "one declined")
	client.GetJSON("/api/me/feedback").AssertUnauthorized()
}
