// Package me is the signed-in player's own corner of the session API: who
// they are, their daily claim, gem history, emblem and game order.
package me

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/economy"
	"app/emblem"
	"app/ledger"
	"app/models"
	"app/readmodel"
	"app/requests"
	"app/services"
	"app/stars"
	"app/support/apierr"
	"app/support/jsjson"
	"app/support/ratelimit"
)

// Me is the signed-in player as the hub UI shows them (GET /api/me and the shared prop).
type Me struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Email     string             `json:"email"`
	Image     *string            `json:"image"`
	Emblem    *string            `json:"emblem"`
	Prestige  int                `json:"prestige"`
	Gems      int                `json:"gems"`
	Stars     int                `json:"stars"`
	Title     string             `json:"title"`
	NextTitle *economy.NextTitle `json:"nextTitle"`
	Claimable economy.ClaimPile  `json:"claimable"`
	Role      string             `json:"role"`
	CreatedAt jsjson.Time        `json:"createdAt"`
}

// Load builds Me for a player, retrying a welcome grant that failed at sign-up (it pays at most once).
func Load(r *web.Request, userID string) (*Me, error) {
	user, err := find(r, userID)
	if err != nil || user == nil {
		return nil, err
	}
	if !user.WelcomeGranted {
		paid, err := ledger.GrantWelcome(r, user.ID)
		if err != nil {
			return nil, err
		}
		if paid {
			if user, err = find(r, userID); err != nil || user == nil {
				return nil, err
			}
		}
	}
	total, err := stars.Count(r, user.ID)
	if err != nil {
		return nil, err
	}

	return &Me{
		ID: user.ID, Name: user.Name, Email: user.Email, Image: user.Image, Emblem: user.Emblem, Prestige: user.Prestige,
		Gems: user.Gems, Stars: total, Title: economy.TitleFor(total), NextTitle: economy.NextTitleFor(total),
		Claimable: economy.PileFor(user.ClaimedThrough, economy.Day(time.Now())), Role: access.Role(r, user),
		CreatedAt: jsjson.Time{Time: user.CreatedAt},
	}, nil
}

func find(ctx context.Context, userID string) (*models.User, error) {
	user, err := db.SelectOne[models.User](ctx, `select `+models.UserColumns+` from "user" u where u.id = ?`, userID)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &user, err
}

// Show is GET /api/me (401 when signed out).
func Show(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	me, err := Load(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	if me == nil {
		return web.Fail(access.ErrUnauthorized)
	}

	return web.JSON(me)
}

// Claim pays every claimable day (POST /api/gems/claim).
func Claim(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	rule := ratelimit.Claim
	rule.Label = "claiming"
	if err := services.From(r).Limiter.Enforce("claim:"+u.ID, rule); err != nil {
		return web.Fail(err)
	}
	res, err := ledger.ClaimDaily(r, u.ID, time.Now())
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(res)
}

// History is the player's ledger (GET /api/gems/history).
func History(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	filter, err := requests.ParseHistory(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	history, err := readmodel.History(r, u.ID, filter)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(history)
}

// Stats is the player's gem flow over a range (GET /api/gems/stats).
func Stats(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	rng, err := requests.ParseStatsRange(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	stats, err := readmodel.Stats(r, u.ID, rng, economy.Day(time.Now()))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(stats)
}

// SaveEmblem saves ({ emblem }) or clears ({ emblem: null }) the player's emblem.
func SaveEmblem(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	body := access.Body(r)
	fields, ok := body.(map[string]any)
	if !ok {
		return web.Fail(apierr.BadRequest("Invalid input: expected object, received " + kind(body)))
	}
	value, present := fields["emblem"]
	saved, err := emblem.Save(r, u.ID, value, present)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(saved)
}

func kind(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case []any:
		return "array"
	case float64:
		return "number"
	case bool:
		return "boolean"
	}

	return "object"
}

// EmblemHistory lists the player's saved emblems.
func EmblemHistory(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	entries, err := emblem.History(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Entries []emblem.HistoryEntry `json:"entries"`
	}{entries})
}

// SaveGameOrder saves the player's own order of the games list ([] clears it).
// Duplicates keep their first place; every slug must be a game they can see.
func SaveGameOrder(r *web.Request) *web.Response {
	viewer := access.Viewer(r)
	if viewer == nil {
		return web.Fail(access.ErrUnauthorized)
	}
	order, err := requests.ParseGameOrder(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	unique := []string{}
	seen := map[string]bool{}
	for _, slug := range order {
		if !seen[slug] {
			seen[slug] = true
			unique = append(unique, slug)
		}
	}
	if len(unique) > 0 {
		known, err := readmodel.KnownSlugs(r, viewer, unique)
		if err != nil {
			return web.Fail(err)
		}
		for _, slug := range unique {
			if !known[slug] {
				return web.Fail(apierr.BadRequest("order: unknown game " + slug))
			}
		}
	}
	var stored models.TextArray
	if len(unique) > 0 {
		stored = unique
	}
	saved, err := db.SelectOne[models.TextArray](r, `update "user" set game_order = ?::text[] where id = ? returning game_order`, stored, viewer.ID)
	if db.IsNotFound(err) {
		return web.Fail(access.ErrUnauthorized)
	}
	if err != nil {
		return web.Fail(err)
	}
	if saved == nil {
		saved = models.TextArray{}
	}

	return web.JSON(struct {
		Order []string `json:"order"`
	}{saved})
}
