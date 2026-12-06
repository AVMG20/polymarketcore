package launch

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/emblem"
	"app/ledger"
	"app/registry"
	"app/stars"
)

// For mints a launch token for a player and app with the player's current
// name, avatar and title, and records the connection (apps may only act on
// connected players).
func (ks *Keys) For(ctx context.Context, userID, appID, hubURL string) (string, error) {
	type row struct {
		ID     string
		Name   string
		Image  *string
		Emblem *string
	}
	player, err := db.SelectOne[row](ctx, `select id, name, image, emblem from "user" where id = ?`, userID)
	if db.IsNotFound(err) {
		return "", ledger.ErrPlayerNotFound
	}
	if err != nil {
		return "", err
	}
	_, title, err := stars.Summary(ctx, userID)
	if err != nil {
		return "", err
	}
	if err := registry.RecordConnection(ctx, userID, appID); err != nil {
		return "", err
	}

	return ks.Mint(ctx, Subject{ID: player.ID, Name: player.Name, Image: emblem.AvatarURL(hubURL, player.ID, player.Image, player.Emblem), Title: title}, appID, hubURL, time.Now())
}
