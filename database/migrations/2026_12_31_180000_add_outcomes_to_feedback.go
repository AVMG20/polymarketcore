package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addOutcomesToFeedback(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
alter table game_feedback add column if not exists outcome text constraint game_feedback_outcome check (outcome in ('resolved', 'declined'));
alter table game_feedback add column if not exists close_note text not null default '';
alter table game_feedback add column if not exists closed_by text references "user" (id) on delete set null;
create index if not exists game_feedback_closed_by_idx on game_feedback using btree (closed_by);

create table if not exists game_feedback_me_toos (
	feedback_id text not null references game_feedback (id) on delete cascade,
	user_id text not null references "user" (id) on delete cascade,
	created_at timestamp with time zone not null default now(),
	primary key (feedback_id, user_id)
);
create index if not exists game_feedback_me_toos_user_id_idx on game_feedback_me_toos using btree (user_id);

alter table notifications drop constraint if exists notifications_kind;
alter table notifications add constraint notifications_kind check (kind in ('feedback', 'reply', 'closed', 'resolved', 'declined', 'reopened', 'broken'));
`)

	return err
}
