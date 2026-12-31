package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createGameFeedbackTables(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
create table if not exists game_feedback (
	id text primary key,
	game text not null references games (slug) on delete restrict,
	user_id text not null references "user" (id) on delete cascade,
	kind text not null,
	title text not null,
	body text not null default '',
	closed_at timestamp with time zone,
	created_at timestamp with time zone not null default now(),
	constraint game_feedback_kind check (kind in ('bug', 'idea', 'other'))
);
create index if not exists game_feedback_game_created_idx on game_feedback using btree (game, created_at desc, id desc);
create index if not exists game_feedback_user_id_idx on game_feedback using btree (user_id);

create table if not exists game_feedback_replies (
	id text primary key,
	feedback_id text not null references game_feedback (id) on delete cascade,
	user_id text not null references "user" (id) on delete cascade,
	body text not null,
	created_at timestamp with time zone not null default now()
);
create index if not exists game_feedback_replies_feedback_created_idx on game_feedback_replies using btree (feedback_id, created_at);
create index if not exists game_feedback_replies_user_id_idx on game_feedback_replies using btree (user_id);
`)

	return err
}
