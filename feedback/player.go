package feedback

import (
	"context"

	"go.laravel.com/db"

	"app/readmodel"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

// Locate is the slug of the game a thread is on, for callers that only have
// the thread's id. Whether the player sees that game is still to be checked.
func Locate(ctx context.Context, id string) (string, error) {
	slug, err := db.SelectOne[string](ctx, `select game from game_feedback where id = ?`, id)
	if db.IsNotFound(err) {
		return "", errNotFound
	}

	return slug, err
}

// Give opens a thread as the player.
func Give(ctx context.Context, player *readmodel.Viewer, slug string, thread NewThread) (Detail, error) {
	if _, err := readmodel.VisibleGame(ctx, player, slug); err != nil {
		return Detail{}, err
	}
	if err := services.From(ctx).Limiter.Enforce("feedback:"+player.ID, ratelimit.Feedback); err != nil {
		return Detail{}, err
	}
	id, err := Open(ctx, player.ID, slug, thread)
	if err != nil {
		return Detail{}, err
	}

	return Find(ctx, player, slug, id)
}

// Answer replies to a thread as the player.
func Answer(ctx context.Context, player *readmodel.Viewer, slug, id, body string) (Detail, error) {
	if _, err := Find(ctx, player, slug, id); err != nil {
		return Detail{}, err
	}
	if err := services.From(ctx).Limiter.Enforce("feedback-reply:"+player.ID, ratelimit.FeedbackReply); err != nil {
		return Detail{}, err
	}
	if err := Reply(ctx, player.ID, id, body); err != nil {
		return Detail{}, err
	}

	return Find(ctx, player, slug, id)
}

// Change closes or reopens a thread; Outcome and Note are for closing.
type Change struct {
	Open    bool
	Outcome string
	Note    string
}

// Update closes or reopens a thread as the player.
func Update(ctx context.Context, player *readmodel.Viewer, slug, id string, change Change) (Detail, error) {
	thread, err := Find(ctx, player, slug, id)
	switch {
	case err != nil:
		return Detail{}, err
	case !thread.CanClose:
		return Detail{}, apierr.Forbidden("Only the author, the game's maker and admins can close or reopen feedback")
	case change.Outcome != "" && !thread.CanResolve:
		return Detail{}, apierr.Forbidden("Only the game's maker and admins can say how feedback ended")
	case change.Open:
		err = Reopen(ctx, player.ID, id)
	default:
		err = Close(ctx, player.ID, id, change.Outcome, change.Note)
	}
	if err != nil {
		return Detail{}, err
	}

	return Find(ctx, player, slug, id)
}

// MeToo says the player has the same bug, or takes that back.
func MeToo(ctx context.Context, player *readmodel.Viewer, slug, id string, meToo bool) (Detail, error) {
	thread, err := Find(ctx, player, slug, id)
	if err != nil {
		return Detail{}, err
	}
	if meToo && !thread.CanMeToo {
		return Detail{}, apierr.BadRequest(`"Me too" is for open bugs that someone else reported`)
	}
	if err := SetMeToo(ctx, player.ID, id, meToo); err != nil {
		return Detail{}, err
	}

	return Find(ctx, player, slug, id)
}
