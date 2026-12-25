package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addVideoToGames(ctx context.Context) error {
	_, err := db.Exec(ctx, `alter table games add column if not exists video text`)

	return err
}
