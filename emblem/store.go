package emblem

import (
	"context"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/support/apierr"
	"app/support/jsjson"
	"app/support/random"
)

// AvatarURL is the player's avatar for other apps (launch tokens, /api/v1/players/:id):
// their emblem's SVG when they drew one, else their image.
func AvatarURL(hubURL, playerID string, image, emblem *string) *string {
	if emblem != nil && Parse(*emblem) != nil {
		u := strings.TrimRight(hubURL, "/") + "/emblems/" + url.PathEscape(playerID) + ".svg?v=" + VersionOf(*emblem)

		return &u
	}

	return image
}

// PlayerSVG renders a player's emblem, with its version, or "" when they have none.
func PlayerSVG(ctx context.Context, userID string) (string, string, error) {
	if userID == "" {
		return "", "", nil
	}
	stored, err := db.SelectOne[*string](ctx, `select emblem from "user" where id = ?`, userID)
	if db.IsNotFound(err) || (err == nil && stored == nil) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	svg := RenderSVG(*stored)
	if svg == "" {
		return "", "", nil
	}

	return svg, VersionOf(*stored), nil
}

// Saved is what PUT /api/me/emblem answers.
type Saved struct {
	Emblem    *string `json:"emblem"`
	HistoryID *string `json:"historyId"`
}

// Save sets the player's emblem, or clears it with a nil input. A save also
// lands in their history, which keeps the newest HistoryLimit; saving the
// newest entry again adds nothing. The user row is updated first, which
// locks it: parallel saves for one player run one after another.
func Save(ctx context.Context, userID string, input any, present bool) (Saved, error) {
	if !present {
		return Saved{}, apierr.BadRequest("emblem is required (an emblem, or null to clear it)")
	}
	var serialized *string
	if input != nil {
		s := Serialize(input)
		if s == "" {
			return Saved{}, apierr.BadRequest("emblem is not a valid emblem")
		}
		serialized = &s
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (Saved, error) {
		res, err := db.Exec(ctx, `update "user" set emblem = ? where id = ?`, serialized, userID)
		if err != nil {
			return Saved{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Saved{}, apierr.Unauthorized("Unauthorized")
		}
		if serialized == nil {
			return Saved{}, nil
		}
		type row struct {
			ID     string
			Emblem string
		}
		latest, err := db.SelectOne[row](ctx, `select id, emblem from emblem_history where user_id = ? order by created_at desc limit 1`, userID)
		if err == nil && latest.Emblem == *serialized {
			return Saved{Emblem: serialized, HistoryID: &latest.ID}, nil
		}
		if err != nil && !db.IsNotFound(err) {
			return Saved{}, err
		}
		id := random.ID()
		if _, err := db.Exec(ctx, `insert into emblem_history (id, user_id, emblem) values (?, ?, ?)`, id, userID, *serialized); err != nil {
			return Saved{}, err
		}
		if _, err := db.Exec(ctx, `delete from emblem_history where user_id = ? and id not in (
			select id from emblem_history where user_id = ? order by created_at desc, id desc limit ?)`, userID, userID, HistoryLimit); err != nil {
			return Saved{}, err
		}

		return Saved{Emblem: serialized, HistoryID: &id}, nil
	})
}

// HistoryEntry is one saved emblem.
type HistoryEntry struct {
	ID        string      `json:"id"`
	Emblem    string      `json:"emblem"`
	CreatedAt jsjson.Time `json:"createdAt"`
}

// History lists the player's saved emblems, newest first.
func History(ctx context.Context, userID string) ([]HistoryEntry, error) {
	type row struct {
		ID        string
		Emblem    string
		CreatedAt time.Time
	}
	rows, err := db.Select[row](ctx, `select id, emblem, created_at from emblem_history where user_id = ? order by created_at desc, id desc limit ?`, userID, HistoryLimit)
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, len(rows))
	for i, r := range rows {
		out[i] = HistoryEntry{ID: r.ID, Emblem: r.Emblem, CreatedAt: jsjson.Time{Time: r.CreatedAt}}
	}

	return out, nil
}
