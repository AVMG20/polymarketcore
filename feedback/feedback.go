// Package feedback holds the threads players open on a game: bugs, ideas and
// other remarks, with replies. Whoever sees a game reads and writes its
// feedback; the author, the game's maker and admins close and reopen a
// thread, only the maker and admins say how it ended, and only the author and
// admins delete one. feedback.go reads and writes, player.go checks what a
// player may do.
package feedback

import (
	"cmp"
	"context"
	"time"

	"go.laravel.com/db"

	"app/notifications"
	"app/readmodel"
	"app/support/apierr"
	"app/support/jsjson"
	"app/support/random"
)

// Kinds are what a thread can be about.
var Kinds = []string{"bug", "idea", "other"}

// Outcomes are how the maker can say a thread ended. A thread closed without
// one was withdrawn by its author, or closed before outcomes existed.
var Outcomes = []string{"resolved", "declined"}

// PageSize is how many threads a list holds before "show more".
const PageSize = 30

// Thread is a thread as a list shows it.
type Thread struct {
	ID        string              `json:"id"`
	Kind      string              `json:"kind"`
	Title     string              `json:"title"`
	Open      bool                `json:"open"`
	Outcome   *string             `json:"outcome"`
	Game      readmodel.GameRef   `json:"game"`
	Author    readmodel.PlayerRef `json:"author"`
	Replies   int                 `json:"replies"`
	MeToos    int                 `json:"meToos"`
	CreatedAt jsjson.Time         `json:"createdAt"`
	// Excerpt is the start of the text, for agents; the site's lists don't show it.
	Excerpt string `json:"-"`
}

// Page is a page of threads, newest first.
type Page struct {
	Threads []Thread `json:"threads"`
	More    bool     `json:"more"`
}

// List is a page of a game's threads, and how many there are.
type List struct {
	Page
	Game   readmodel.GameRef `json:"game"`
	Open   int               `json:"open"`
	Closed int               `json:"closed"`
}

// Post is the opening text of a thread or a reply to it.
type Post struct {
	ID     string              `json:"id"`
	Body   string              `json:"body"`
	Author readmodel.PlayerRef `json:"author"`
	// Maker marks posts by the game's maker.
	Maker     bool        `json:"maker"`
	CanDelete bool        `json:"canDelete"`
	CreatedAt jsjson.Time `json:"createdAt"`
}

// Detail is one thread with its replies, oldest first.
type Detail struct {
	Game     readmodel.GameRef `json:"game"`
	Kind     string            `json:"kind"`
	Title    string            `json:"title"`
	Open     bool              `json:"open"`
	Closing  *Closing          `json:"closing"`
	CanClose bool              `json:"canClose"`
	// CanResolve is whether the viewer closes it with an outcome.
	CanResolve bool `json:"canResolve"`
	// MeToos counts the other players with the same bug, MeToo is whether the
	// viewer is one and CanMeToo whether they can say so.
	MeToos   int    `json:"meToos"`
	MeToo    bool   `json:"meToo"`
	CanMeToo bool   `json:"canMeToo"`
	Post     Post   `json:"post"`
	Replies  []Post `json:"replies"`
}

// Closing is how a thread ended.
type Closing struct {
	Outcome *string `json:"outcome"`
	Note    string  `json:"note"`
	// By is nil for threads closed before the hub kept it.
	By *readmodel.PlayerRef `json:"by"`
	At jsjson.Time          `json:"at"`
}

// The post's own id is aliased: the author's columns bring an id too.
type postRow struct {
	PostID    string
	Body      string
	CreatedAt time.Time
	readmodel.PlayerRef
}

func (p postRow) post(game readmodel.GameRef, viewer *readmodel.Viewer) Post {
	return Post{ID: p.PostID, Body: p.Body, Author: p.PlayerRef, Maker: game.MadeBy(p.ID), CanDelete: viewer.Admin || viewer.ID == p.ID,
		CreatedAt: jsjson.Time{Time: p.CreatedAt}}
}

const authorColumns = `u.id, u.name, u.image, u.emblem, u.prestige`

// Threads lists a game's open or closed threads; before is the id of the last one already shown.
func Threads(ctx context.Context, viewer *readmodel.Viewer, slug string, open bool, before string) (List, error) {
	game, err := readmodel.VisibleGame(ctx, viewer, slug)
	if err != nil {
		return List{}, err
	}
	list := List{Game: game}
	type countRow struct {
		Open   int
		Closed int
	}
	counts, err := db.SelectOne[countRow](ctx, `select (count(*) filter (where closed_at is null))::int as open, (count(*) filter (where closed_at is not null))::int as closed
		from game_feedback where game = ?`, slug)
	if err != nil {
		return List{}, err
	}
	list.Open, list.Closed = counts.Open, counts.Closed
	list.Page, err = Search(ctx, viewer, Filter{Game: slug, Status: map[bool]string{true: "open", false: "closed"}[open], Before: before})

	return list, err
}

// Filter picks threads; empty fields don't narrow it.
type Filter struct {
	Game string
	// Author is a player's id.
	Author string
	// OnOwnGames keeps the games the viewer made, and for admins those of apps without an owner.
	OnOwnGames bool
	// Status is open or closed.
	Status string
	Kind   string
	// Before is the id of the last thread already shown.
	Before string
}

// Search lists threads on games the viewer sees.
func Search(ctx context.Context, viewer *readmodel.Viewer, filter Filter) (Page, error) {
	where, args := readmodel.VisibleGameSQL(viewer)
	narrow := func(condition string, values ...any) {
		where, args = where+` and `+condition, append(args, values...)
	}
	if filter.Game != "" {
		narrow(`f.game = ?`, filter.Game)
	}
	if filter.Author != "" {
		narrow(`f.user_id = ?`, filter.Author)
	}
	if filter.OnOwnGames {
		narrow(`(a.owner_user_id = ? or (a.owner_user_id is null and ?))`, viewer.ID, viewer.Admin)
	}
	if filter.Status != "" {
		narrow(`(f.closed_at is null) = ?`, filter.Status == "open")
	}
	if filter.Kind != "" {
		narrow(`f.kind = ?`, filter.Kind)
	}
	if filter.Before != "" {
		narrow(`(f.created_at, f.id) < (select b.created_at, b.id from game_feedback b where b.id = ?)`, filter.Before)
	}
	type threadRow struct {
		ThreadID   string
		Kind       string
		Title      string
		Excerpt    string
		Open       bool
		Outcome    *string
		Replies    int
		MeToos     int
		GameSlug   string
		GameName   string
		GameIcon   *string
		GameAccent *string
		CreatedAt  time.Time
		readmodel.PlayerRef
	}
	rows, err := db.Select[threadRow](ctx, `select f.id as thread_id, f.kind, f.title, case when length(f.body) > 600 then left(f.body, 600) || '…' else f.body end as excerpt, f.closed_at is null as open, f.outcome, f.created_at,
			(select count(*)::int from game_feedback_replies r where r.feedback_id = f.id) as replies,
			(select count(*)::int from game_feedback_me_toos m where m.feedback_id = f.id) as me_toos,
			g.slug as game_slug, g.name as game_name, g.icon as game_icon, g.accent as game_accent, `+authorColumns+`
		from game_feedback f join "user" u on u.id = f.user_id join games g on g.slug = f.game join apps a on a.id = g.app_id
		where `+where+` order by f.created_at desc, f.id desc limit ?`, append(args, PageSize+1)...)
	if err != nil {
		return Page{}, err
	}
	page := Page{Threads: make([]Thread, 0, len(rows))}
	if len(rows) > PageSize {
		rows, page.More = rows[:PageSize], true
	}
	for _, r := range rows {
		page.Threads = append(page.Threads, Thread{ID: r.ThreadID, Kind: r.Kind, Title: r.Title, Open: r.Open, Outcome: r.Outcome,
			Game:   readmodel.GameRef{Slug: r.GameSlug, Name: r.GameName, Icon: r.GameIcon, Accent: r.GameAccent},
			Author: r.PlayerRef, Replies: r.Replies, MeToos: r.MeToos, CreatedAt: jsjson.Time{Time: r.CreatedAt}, Excerpt: r.Excerpt})
	}

	return page, nil
}

// Find is one thread of a game with its replies, or 404.
func Find(ctx context.Context, viewer *readmodel.Viewer, slug, id string) (Detail, error) {
	game, err := readmodel.VisibleGame(ctx, viewer, slug)
	if err != nil {
		return Detail{}, err
	}
	type threadRow struct {
		Kind      string
		Title     string
		ClosedAt  *time.Time
		ClosedBy  *string
		Outcome   *string
		CloseNote string
		MeToos    int
		MeToo     bool
		postRow
	}
	thread, err := db.SelectOne[threadRow](ctx, `select f.kind, f.title, f.closed_at, f.closed_by, f.outcome, f.close_note,
			(select count(*)::int from game_feedback_me_toos m where m.feedback_id = f.id) as me_toos,
			exists(select 1 from game_feedback_me_toos m where m.feedback_id = f.id and m.user_id = ?) as me_too,
			f.id as post_id, f.body, f.created_at, `+authorColumns+`
		from game_feedback f join "user" u on u.id = f.user_id where f.id = ? and f.game = ?`, viewer.ID, id, slug)
	if db.IsNotFound(err) {
		return Detail{}, errNotFound
	}
	if err != nil {
		return Detail{}, err
	}
	replies, err := db.Select[postRow](ctx, `select r.id as post_id, r.body, r.created_at, `+authorColumns+`
		from game_feedback_replies r join "user" u on u.id = r.user_id where r.feedback_id = ? order by r.created_at asc, r.id asc`, id)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Game: game, Kind: thread.Kind, Title: thread.Title, Open: thread.ClosedAt == nil, MeToos: thread.MeToos, MeToo: thread.MeToo,
		Post: thread.post(game, viewer), Replies: make([]Post, len(replies))}
	detail.CanResolve = viewer.Admin || game.MadeBy(viewer.ID)
	detail.CanClose = detail.CanResolve || viewer.ID == thread.ID
	detail.CanMeToo = detail.Open && thread.Kind == "bug" && viewer.ID != thread.ID
	for i, r := range replies {
		detail.Replies[i] = r.post(game, viewer)
	}
	if thread.ClosedAt != nil {
		detail.Closing = &Closing{Outcome: thread.Outcome, Note: thread.CloseNote, At: jsjson.Time{Time: *thread.ClosedAt}}
	}
	if thread.ClosedAt != nil && thread.ClosedBy != nil {
		by, err := db.SelectOne[readmodel.PlayerRef](ctx, `select `+authorColumns+` from "user" u where u.id = ?`, *thread.ClosedBy)
		if err != nil {
			return Detail{}, err
		}
		detail.Closing.By = &by
	}

	return detail, nil
}

var errNotFound = apierr.NotFound("Feedback not found")

// NewThread is what opening a thread takes.
type NewThread struct {
	Kind  string
	Title string
	Body  string
}

// Open starts a thread on a game and returns its id.
func Open(ctx context.Context, userID, slug string, thread NewThread) (string, error) {
	id := random.ID()
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `insert into game_feedback (id, game, user_id, kind, title, body) values (?, ?, ?, ?, ?, ?)`,
			id, slug, userID, thread.Kind, thread.Title, thread.Body); err != nil {
			return err
		}

		return notifications.Opened(ctx, userID, id)
	})

	return id, err
}

// Reply adds a reply to a thread.
func Reply(ctx context.Context, userID, id, body string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		replyID := random.ID()
		if _, err := db.Exec(ctx, `insert into game_feedback_replies (id, feedback_id, user_id, body) values (?, ?, ?, ?)`, replyID, id, userID, body); err != nil {
			return err
		}

		return notifications.Replied(ctx, userID, id, replyID)
	})
}

// Close closes a thread, with how it ended ("" for no outcome) and a note; a closed one stays as it was.
func Close(ctx context.Context, userID, id, outcome, note string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		res, err := db.Exec(ctx, `update game_feedback set closed_at = now(), closed_by = ?, outcome = nullif(?, ''), close_note = ? where id = ? and closed_at is null`,
			userID, outcome, note, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}

		return notifications.Changed(ctx, userID, id, cmp.Or(outcome, "closed"))
	})
}

// Reopen opens a closed thread again. Its author reopening a fixed bug means the fix didn't work.
func Reopen(ctx context.Context, userID, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		broken, err := db.SelectOne[bool](ctx, `select coalesce(kind = 'bug' and outcome = 'resolved' and user_id = ?, false) from game_feedback
			where id = ? and closed_at is not null for update`, userID, id)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `update game_feedback set closed_at = null, closed_by = null, outcome = null, close_note = '' where id = ?`, id); err != nil {
			return err
		}
		kind := "reopened"
		if broken {
			kind = "broken"
		}

		return notifications.Changed(ctx, userID, id, kind)
	})
}

// SetMeToo adds or removes a player from those who have the same bug.
func SetMeToo(ctx context.Context, userID, id string, meToo bool) error {
	query := `delete from game_feedback_me_toos where feedback_id = ? and user_id = ?`
	if meToo {
		query = `insert into game_feedback_me_toos (feedback_id, user_id) values (?, ?) on conflict do nothing`
	}
	_, err := db.Exec(ctx, query, id, userID)

	return err
}

// Delete removes a thread and its replies.
func Delete(ctx context.Context, id string) error {
	_, err := db.Exec(ctx, `delete from game_feedback where id = ?`, id)

	return err
}

// DeleteReply removes one reply.
func DeleteReply(ctx context.Context, id string) error {
	_, err := db.Exec(ctx, `delete from game_feedback_replies where id = ?`, id)

	return err
}
