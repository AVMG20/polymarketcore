// Package feedback holds the threads players open on a game: bugs, ideas and
// other remarks, with replies. Whoever sees a game reads and writes its
// feedback; the author, the game's maker and admins close and reopen a
// thread, and only the author and admins delete one.
package feedback

import (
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

// PageSize is how many threads a list holds before "show more".
const PageSize = 30

// Thread is a thread as a list shows it.
type Thread struct {
	ID        string              `json:"id"`
	Kind      string              `json:"kind"`
	Title     string              `json:"title"`
	Open      bool                `json:"open"`
	Author    readmodel.PlayerRef `json:"author"`
	Replies   int                 `json:"replies"`
	CreatedAt jsjson.Time         `json:"createdAt"`
}

// List is a page of a game's threads, newest first, and how many there are.
type List struct {
	Game    readmodel.GameRef `json:"game"`
	Threads []Thread          `json:"threads"`
	Open    int               `json:"open"`
	Closed  int               `json:"closed"`
	More    bool              `json:"more"`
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
	CanClose bool              `json:"canClose"`
	Post     Post              `json:"post"`
	Replies  []Post            `json:"replies"`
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
	list := List{Game: game, Threads: []Thread{}}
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

	query, args := ``, []any{slug, open}
	if before != "" {
		query, args = ` and (f.created_at, f.id) < (select b.created_at, b.id from game_feedback b where b.id = ?)`, append(args, before)
	}
	type threadRow struct {
		ThreadID  string
		Kind      string
		Title     string
		Open      bool
		Replies   int
		CreatedAt time.Time
		readmodel.PlayerRef
	}
	rows, err := db.Select[threadRow](ctx, `select f.id as thread_id, f.kind, f.title, f.closed_at is null as open, f.created_at,
			(select count(*)::int from game_feedback_replies r where r.feedback_id = f.id) as replies, `+authorColumns+`
		from game_feedback f join "user" u on u.id = f.user_id
		where f.game = ? and (f.closed_at is null) = ?`+query+`
		order by f.created_at desc, f.id desc limit ?`, append(args, PageSize+1)...)
	if err != nil {
		return List{}, err
	}
	if len(rows) > PageSize {
		rows, list.More = rows[:PageSize], true
	}
	for _, r := range rows {
		list.Threads = append(list.Threads, Thread{ID: r.ThreadID, Kind: r.Kind, Title: r.Title, Open: r.Open, Author: r.PlayerRef, Replies: r.Replies,
			CreatedAt: jsjson.Time{Time: r.CreatedAt}})
	}

	return list, nil
}

// Find is one thread of a game with its replies, or 404.
func Find(ctx context.Context, viewer *readmodel.Viewer, slug, id string) (Detail, error) {
	game, err := readmodel.VisibleGame(ctx, viewer, slug)
	if err != nil {
		return Detail{}, err
	}
	type threadRow struct {
		Kind  string
		Title string
		Open  bool
		postRow
	}
	thread, err := db.SelectOne[threadRow](ctx, `select f.kind, f.title, f.closed_at is null as open, f.id as post_id, f.body, f.created_at, `+authorColumns+`
		from game_feedback f join "user" u on u.id = f.user_id where f.id = ? and f.game = ?`, id, slug)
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
	detail := Detail{Game: game, Kind: thread.Kind, Title: thread.Title, Open: thread.Open, Post: thread.post(game, viewer), Replies: make([]Post, len(replies))}
	detail.CanClose = detail.Post.CanDelete || game.MadeBy(viewer.ID)
	for i, r := range replies {
		detail.Replies[i] = r.post(game, viewer)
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

// SetOpen closes or reopens a thread; one that already is as asked stays as it was.
func SetOpen(ctx context.Context, userID, id string, open bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		res, err := db.Exec(ctx, `update game_feedback set closed_at = case when ? then null else now() end where id = ? and (closed_at is null) <> ?`, open, id, open)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}

		return notifications.Closed(ctx, userID, id, open)
	})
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
