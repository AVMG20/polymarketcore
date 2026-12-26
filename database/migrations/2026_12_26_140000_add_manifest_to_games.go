package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addManifestToGames keeps what the app last declared per game, so pushing
// the same manifest again leaves the owner's edits in the hub alone.
func addManifestToGames(ctx context.Context) error {
	if _, err := db.Exec(ctx, `alter table games add column if not exists manifest jsonb`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `create index if not exists play_sessions_user_game_idx on play_sessions using btree (user_id, game)`)

	return err
}
