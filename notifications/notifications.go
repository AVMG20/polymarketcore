// Package notifications tells players what happened to feedback they care
// about: new threads on their games, replies, and how threads they opened or
// said "me too" on end. Each is a row, pushed to the player's open pages over
// the presence socket once its transaction commits.
package notifications

import (
	"context"
	"encoding/json"
	"time"

	"go.laravel.com/db"

	"app/models"
	"app/readmodel"
	"app/services"
	"app/support/jsjson"
	"app/support/random"
)

// PageSize is how many notifications a list holds before "show more".
const PageSize = 30

// Notification is one notification as its player sees it.
type Notification struct {
	ID string `json:"id"`
	// Kind is feedback (a new thread), reply, or a change (see Changed).
	Kind         string              `json:"kind"`
	Read         bool                `json:"read"`
	Actor        readmodel.PlayerRef `json:"actor"`
	FeedbackID   string              `json:"feedbackId"`
	FeedbackKind string              `json:"feedbackKind"`
	Title        string              `json:"title"`
	// Mine marks the player's own thread.
	Mine bool `json:"mine"`
	// Note is what the closer wrote, on closed, resolved and declined.
	Note      string            `json:"note"`
	Game      readmodel.GameRef `json:"game"`
	CreatedAt jsjson.Time       `json:"createdAt"`
}

// List is a page of a player's notifications, newest first.
type List struct {
	Notifications []Notification `json:"notifications"`
	Unread        int            `json:"unread"`
	More          bool           `json:"more"`
}

// For lists a player's notifications; before is the id of the last one already shown.
func For(ctx context.Context, userID, before string) (List, error) {
	where, args := `n.user_id = ?`, []any{userID}
	if before != "" {
		where, args = where+` and (n.created_at, n.id) < (select b.created_at, b.id from notifications b where b.id = ? and b.user_id = n.user_id)`, append(args, before)
	}
	rows, err := load(ctx, where, append(args, PageSize+1)...)
	if err != nil {
		return List{}, err
	}
	unread, err := Unread(ctx, userID)
	if err != nil {
		return List{}, err
	}
	list := List{Notifications: make([]Notification, 0, len(rows)), Unread: unread}
	for i, r := range rows {
		if i == PageSize {
			list.More = true

			break
		}
		list.Notifications = append(list.Notifications, r.notification())
	}

	return list, nil
}

// Unread counts a player's unread notifications.
func Unread(ctx context.Context, userID string) (int, error) {
	return db.SelectOne[int](ctx, `select count(*)::int from notifications where user_id = ? and read_at is null`, userID)
}

// The notification's own id is aliased: the actor's columns bring an id too.
type row struct {
	NotificationID string
	UserID         string
	Kind           string
	Read           bool
	FeedbackID     string
	FeedbackKind   string
	Title          string
	Mine           bool
	Note           string
	GameSlug       string
	GameName       string
	GameIcon       *string
	GameAccent     *string
	CreatedAt      time.Time
	readmodel.PlayerRef
}

func (r row) notification() Notification {
	return Notification{ID: r.NotificationID, Kind: r.Kind, Read: r.Read, Actor: r.PlayerRef, FeedbackID: r.FeedbackID, FeedbackKind: r.FeedbackKind,
		Title: r.Title, Mine: r.Mine, Note: r.Note,
		Game: readmodel.GameRef{Slug: r.GameSlug, Name: r.GameName, Icon: r.GameIcon, Accent: r.GameAccent}, CreatedAt: jsjson.Time{Time: r.CreatedAt}}
}

func load(ctx context.Context, where string, args ...any) ([]row, error) {
	return db.Select[row](ctx, `select n.id as notification_id, n.user_id, n.kind, n.read_at is not null as read, n.feedback_id, f.kind as feedback_kind, f.title,
			f.user_id = n.user_id as mine, case when n.kind in ('closed', 'resolved', 'declined') then f.close_note else '' end as note,
			g.slug as game_slug, g.name as game_name, g.icon as game_icon, g.accent as game_accent, n.created_at, u.id, u.name, u.image, u.emblem, u.prestige
		from notifications n join game_feedback f on f.id = n.feedback_id join games g on g.slug = f.game join "user" u on u.id = n.actor_id
		where `+where+` order by n.created_at desc, n.id desc limit ?`, args...)
}

// Admins stand in as the maker of games run by the hub (apps without an owner).
const isMaker = `(u.id = a.owner_user_id or (a.owner_user_id is null and (u.role = 'admin' or lower(u.email) = any(?::text[]))))`

// Opened tells the game's maker about a new thread.
func Opened(ctx context.Context, actorID, feedbackID string) error {
	return notify(ctx, "feedback", actorID, feedbackID, nil, isMaker, adminEmails(ctx))
}

// Replied tells the maker, the thread's author and everyone who replied before.
func Replied(ctx context.Context, actorID, feedbackID, replyID string) error {
	return notify(ctx, "reply", actorID, feedbackID, &replyID,
		`(u.id = f.user_id or u.id in (select r.user_id from game_feedback_replies r where r.feedback_id = f.id) or `+isMaker+`)`, adminEmails(ctx))
}

// Changed tells the thread's author and everyone who said "me too" that
// someone else closed it (closed, resolved or declined) or reopened it
// (reopened, or broken when a fix didn't work). The maker hears about a
// reopened thread too. Only the last change stays, so switching back and
// forth can't pile up.
func Changed(ctx context.Context, actorID, feedbackID, kind string) error {
	if _, err := db.Exec(ctx, `delete from notifications where feedback_id = ? and kind not in ('feedback', 'reply')`, feedbackID); err != nil {
		return err
	}
	who, args := `u.id = f.user_id or u.id in (select m.user_id from game_feedback_me_toos m where m.feedback_id = f.id)`, []any{}
	if kind == "reopened" || kind == "broken" {
		who, args = who+` or `+isMaker, append(args, adminEmails(ctx))
	}

	return notify(ctx, kind, actorID, feedbackID, nil, `(`+who+`)`, args...)
}

func adminEmails(ctx context.Context) models.TextArray {
	return append(models.TextArray{}, services.From(ctx).AdminEmails...)
}

// notify writes one row per player matching who, the actor aside, and pushes them after the commit.
func notify(ctx context.Context, kind, actorID, feedbackID string, replyID *string, who string, args ...any) error {
	players, err := db.Select[string](ctx, `select u.id from game_feedback f join games g on g.slug = f.game join apps a on a.id = g.app_id cross join "user" u
		where f.id = ? and u.id <> ? and `+who, append([]any{feedbackID, actorID}, args...)...)
	if err != nil || len(players) == 0 {
		return err
	}
	ids := make(models.TextArray, len(players))
	for i := range ids {
		ids[i] = random.ID()
	}
	if _, err := db.Exec(ctx, `insert into notifications (id, user_id, kind, actor_id, feedback_id, reply_id)
		select t.id, t.user_id, ?, ?, ?, ? from unnest(?::text[], ?::text[]) as t (id, user_id)`,
		kind, actorID, feedbackID, replyID, ids, models.TextArray(players)); err != nil {
		return err
	}

	return db.AfterCommit(ctx, func(ctx context.Context) error { return push(ctx, ids, players) })
}

// message is what the presence socket sends: the unread count, and the notification that raised it.
type message struct {
	Unread       int           `json:"unread"`
	Notification *Notification `json:"notification,omitempty"`
}

func push(ctx context.Context, ids, players []string) error {
	rows, err := load(ctx, `n.id in (?)`, db.In(ids), len(ids))
	if err != nil {
		return err
	}
	type unreadRow struct {
		UserID string
		N      int
	}
	counts, err := db.Select[unreadRow](ctx, `select user_id, count(*)::int as n from notifications where user_id in (?) and read_at is null group by user_id`, db.In(players))
	if err != nil {
		return err
	}
	unread := map[string]int{}
	for _, c := range counts {
		unread[c.UserID] = c.N
	}
	for _, r := range rows {
		n := r.notification()
		send(ctx, r.UserID, message{Unread: unread[r.UserID], Notification: &n})
	}

	return nil
}

func send(ctx context.Context, userID string, m message) {
	raw, _ := json.Marshal(m)
	services.From(ctx).Presence.SendTo(userID, string(raw))
}

// MarkRead marks a player's notifications read, up to and including the one
// with id through, or all about one thread, and tells their other pages.
func MarkRead(ctx context.Context, userID, through, feedbackID string) (int, error) {
	where, arg := `feedback_id = ?`, feedbackID
	if through != "" {
		where, arg = `(created_at, id) <= (select t.created_at, t.id from notifications t where t.id = ? and t.user_id = notifications.user_id)`, through
	}
	res, err := db.Exec(ctx, `update notifications set read_at = now() where user_id = ? and read_at is null and `+where, userID, arg)
	if err != nil {
		return 0, err
	}
	unread, err := Unread(ctx, userID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		send(ctx, userID, message{Unread: unread})
	}

	return unread, nil
}
