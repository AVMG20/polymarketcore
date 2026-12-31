package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createNotificationsTable(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
create table if not exists notifications (
	id text primary key,
	user_id text not null references "user" (id) on delete cascade,
	kind text not null,
	actor_id text not null references "user" (id) on delete cascade,
	feedback_id text not null references game_feedback (id) on delete cascade,
	reply_id text references game_feedback_replies (id) on delete cascade,
	read_at timestamp with time zone,
	created_at timestamp with time zone not null default now(),
	constraint notifications_kind check (kind in ('feedback', 'reply', 'closed', 'reopened'))
);
create index if not exists notifications_user_created_idx on notifications using btree (user_id, created_at desc, id desc);
create index if not exists notifications_unread_idx on notifications using btree (user_id) where read_at is null;
create index if not exists notifications_actor_id_idx on notifications using btree (actor_id);
create index if not exists notifications_feedback_id_idx on notifications using btree (feedback_id);
create index if not exists notifications_reply_id_idx on notifications using btree (reply_id);
`)

	return err
}
