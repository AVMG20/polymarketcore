package feature_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/feedback"
	"app/notifications"
	"app/services"
	"app/support/random"
	"app/tests"
)

// page is an open page of a player: it keeps what the presence socket sent it.
type page struct {
	id       string
	mu       sync.Mutex
	received []string
}

func (p *page) ID() string { return p.id }

func (p *page) Send(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !strings.Contains(text, `"counts"`) {
		p.received = append(p.received, text)
	}

	return nil
}

func (p *page) last(t *testing.T) (int, *notifications.Notification) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.received) == 0 {
		t.Fatal("the page received nothing")
	}
	var m struct {
		Unread       int                         `json:"unread"`
		Notification *notifications.Notification `json:"notification"`
	}
	tests.NoErr(t, json.Unmarshal([]byte(p.received[len(p.received)-1]), &m))

	return m.Unread, m.Notification
}

func openPage(ctx context.Context, userID string) *page {
	p := &page{id: random.ID()}
	services.From(ctx).Presence.Open(p, userID)

	return p
}

func inbox(t *testing.T, client *laraveltest.Client, ctx context.Context, id string) notifications.List {
	t.Helper()

	return as(t, client, ctx, id).GetJSON("/api/me/notifications").AssertOK().JSON[notifications.List]()
}

func kinds(list notifications.List) string {
	out := make([]string, len(list.Notifications))
	for i, n := range list.Notifications {
		out[i] = n.Kind
	}

	return strings.Join(out, " ")
}

func TestTheMakerHearsAboutNewFeedbackAtOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, player := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	first, second, others := openPage(ctx, maker), openPage(ctx, maker), openPage(ctx, player)

	as(t, client, ctx, player).PostJSON("/api/games/"+app.Game+"/feedback", map[string]any{"kind": "bug", "title": "It crashes"}).AssertCreated()
	for _, p := range []*page{first, second} {
		unread, n := p.last(t)
		tests.Equal(t, unread, 1, "unread")
		tests.Equal(t, n.Kind+" "+n.Title+" "+n.Actor.ID+" "+n.Game.Slug, "feedback It crashes "+player+" "+app.Game)
	}
	tests.Equal(t, len(others.received), 0, "sent to the author")

	list := inbox(t, client, ctx, maker)
	tests.Equal(t, list.Unread, 1)
	as(t, client, ctx, maker).PostJSON("/api/me/notifications/read", map[string]any{"through": list.Notifications[0].ID}).AssertOK()
	unread, n := second.last(t)
	tests.Equal(t, unread == 0 && n == nil, true, "read on the other page")
	tests.Equal(t, inbox(t, client, ctx, maker).Notifications[0].Read, true)
}

func TestRepliesReachEveryoneInTheThreadButTheReplier(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, author, helper := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	id, err := feedback.Open(ctx, author, app.Game, feedback.NewThread{Kind: "bug", Title: "x"})
	tests.NoErr(t, err)
	tests.NoErr(t, feedback.Reply(ctx, helper, id, "Same here"))
	tests.NoErr(t, feedback.Reply(ctx, maker, id, "Fixed"))

	tests.Equal(t, kinds(inbox(t, client, ctx, maker)), "reply feedback", "maker")
	tests.Equal(t, kinds(inbox(t, client, ctx, author)), "reply reply", "author")
	tests.Equal(t, kinds(inbox(t, client, ctx, helper)), "reply", "helper")

	as(t, client, ctx, author).PostJSON("/api/me/notifications/read", map[string]any{"feedback": id}).AssertOK()
	tests.Equal(t, inbox(t, client, ctx, author).Unread, 0, "read by opening the thread")
	tests.Equal(t, inbox(t, client, ctx, maker).Unread, 2, "someone else's")

	tests.NoErr(t, feedback.Delete(ctx, id))
	tests.Equal(t, kinds(inbox(t, client, ctx, maker)), "", "after deleting the thread")
}

func TestOnlyTheLastCloseOrReopenIsKept(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, author := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	id, err := feedback.Open(ctx, author, app.Game, feedback.NewThread{Kind: "idea", Title: "x"})
	tests.NoErr(t, err)
	burst := tests.Burst(5, func(int) (bool, error) { return true, feedback.Close(ctx, maker, id, "resolved", "") })
	tests.Equal(t, len(burst.Failed), 0, "failed")
	tests.Equal(t, kinds(inbox(t, client, ctx, author)), "resolved")
	tests.NoErr(t, feedback.Reopen(ctx, maker, id))
	tests.Equal(t, kinds(inbox(t, client, ctx, author)), "reopened")
	tests.NoErr(t, feedback.Close(ctx, author, id, "", ""))
	tests.Equal(t, kinds(inbox(t, client, ctx, author)), "", "their own close")
}

func TestAdminsHearAboutFeedbackOnTheHubsOwnGames(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	admin, player := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set role = 'admin' where id = ?`, admin)
	tests.NoErr(t, err)
	own := tests.CreateAppWithGame(t, ctx, 1)
	made := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: tests.CreatePlayer(t, ctx, 0)})
	for _, app := range []tests.TestApp{own, made} {
		_, err := feedback.Open(ctx, player, app.Game, feedback.NewThread{Kind: "idea", Title: "For " + app.Game})
		tests.NoErr(t, err)
	}
	titles := []string{}
	for _, n := range inbox(t, client, ctx, admin).Notifications {
		if n.Actor.ID == player {
			titles = append(titles, n.Title)
		}
	}
	tests.Equal(t, strings.Join(titles, ","), "For "+own.Game)
}

func TestNotificationsArePrivateAndChecked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, player := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	_, err := feedback.Open(ctx, player, app.Game, feedback.NewThread{Kind: "idea", Title: "x"})
	tests.NoErr(t, err)
	through := inbox(t, client, ctx, maker).Notifications[0].ID
	as(t, client, ctx, player).PostJSON("/api/me/notifications/read", map[string]any{"through": through}).AssertOK()
	tests.Equal(t, inbox(t, client, ctx, maker).Unread, 1, "another player marked it read")
	as(t, client, ctx, maker).PostJSON("/api/me/notifications/read", map[string]any{}).AssertBadRequest()
	client.GetJSON("/api/me/notifications").AssertUnauthorized()
}

func TestPlayersHearHowTheirBugEndedAndTheMakerWhenItIsStillBroken(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	maker, author, same := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: maker})
	id, err := feedback.Open(ctx, author, app.Game, feedback.NewThread{Kind: "bug", Title: "x"})
	tests.NoErr(t, err)
	tests.NoErr(t, feedback.SetMeToo(ctx, same, id, true))
	screen := openPage(ctx, author)

	tests.NoErr(t, feedback.Close(ctx, maker, id, "resolved", "Update 2"))
	_, n := screen.last(t)
	tests.Equal(t, n.Kind+" "+n.FeedbackKind+" "+n.Note, "resolved bug Update 2")
	tests.Equal(t, n.Mine, true, "the author's own")
	tests.Equal(t, inbox(t, client, ctx, same).Notifications[0].Mine, false, "me too")

	burst := tests.Burst(5, func(int) (bool, error) { return true, feedback.Reopen(ctx, author, id) })
	tests.Equal(t, len(burst.Failed), 0, "failed")
	tests.Equal(t, kinds(inbox(t, client, ctx, maker)), "broken feedback", "maker")
	tests.Equal(t, kinds(inbox(t, client, ctx, same)), "broken", "me too")

	tests.NoErr(t, feedback.Close(ctx, maker, id, "declined", ""))
	tests.NoErr(t, feedback.Reopen(ctx, author, id))
	tests.Equal(t, kinds(inbox(t, client, ctx, maker)), "reopened feedback", "after a decline")
}
