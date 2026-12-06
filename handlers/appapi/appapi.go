// Package appapi is the app API (contract §2): /api/v1, authenticated with
// the app's API key. An app may only touch its own games, spends and
// connected players.
package appapi

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/emblem"
	"app/ledger"
	"app/models"
	"app/registry"
	"app/requests"
	"app/services"
	"app/spends"
	"app/stars"
	"app/support/apierr"
	"app/support/jsjson"
	"app/support/ratelimit"
)

type appKey struct{}

// Auth authenticates the app key, rate-limits the app (600 per 10 s when
// verified, 60 otherwise) and marks it as seen, at most once a minute.
type Auth struct{}

func (Auth) Handle(r *web.Request, next web.Next) *web.Response {
	app, err := registry.Authenticate(r, r.Header.Get("Authorization"))
	if err != nil {
		return web.Fail(err)
	}
	rule := ratelimit.UnverifiedApp
	if app.Verified {
		rule = ratelimit.VerifiedApp
	}
	rule.Label = "app " + app.ID
	if err := services.From(r).Limiter.Enforce("app:"+app.ID, rule); err != nil {
		return web.Fail(err)
	}
	if err := registry.MarkSeen(r, app.ID); err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(context.WithValue(r.Context(), appKey{}, app)))
}

// App is the app Auth authenticated.
func App(r *web.Request) *models.App {
	app, _ := r.Context().Value(appKey{}).(*models.App)

	return app
}

// Ping is the heartbeat: every /api/v1 call marks the app as seen; this one does nothing else.
func Ping(r *web.Request) *web.Response {
	app := App(r)

	return web.JSON(struct {
		OK       bool   `json:"ok"`
		App      string `json:"app"`
		Verified bool   `json:"verified"`
		Time     string `json:"time"`
	}{true, app.ID, app.Verified, jsjson.ISO(time.Now())})
}

// Manifest declares the app's games and their star levels.
func Manifest(r *web.Request) *web.Response {
	manifest, err := requests.ParseManifest(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	games, err := registry.ApplyManifest(r, App(r).ID, manifest)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Games []registry.ManifestGameResult `json:"games"`
	}{games})
}

// Player is a connected player: id, name, avatar, gems, counted stars and title.
func Player(r *web.Request) *web.Response {
	app := App(r)
	type row struct {
		ID     string
		Name   string
		Image  *string
		Emblem *string
		Gems   int
	}
	player, err := db.SelectOne[row](r, `select id, name, image, emblem, gems from "user" where id = ?`, r.PathValue("playerId"))
	if db.IsNotFound(err) {
		return web.Fail(ledger.ErrPlayerNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := registry.AssertConnected(r, app.ID, player.ID); err != nil {
		return web.Fail(err)
	}
	total, title, err := stars.Summary(r, player.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Image *string `json:"image"`
		Gems  int     `json:"gems"`
		Stars int     `json:"stars"`
		Title string  `json:"title"`
	}{player.ID, player.Name, emblem.AvatarURL(services.From(r).HubURL(r.Request), player.ID, player.Image, player.Emblem), player.Gems, total, title})
}

// Spend spends a player's gems for one of the app's games.
func Spend(r *web.Request) *web.Response {
	in, err := requests.ParseSpend(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	res, err := spends.Make(r, spends.Spend{AppID: App(r).ID, PlayerID: in.PlayerID, Amount: in.Amount, Game: in.Game, Reason: in.Reason, IdempotencyKey: in.IdempotencyKey})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		SpendID string `json:"spendId"`
		Gems    int    `json:"gems"`
	}{res.SpendID, res.Gems})
}

// Refund refunds one of the app's own spends.
func Refund(r *web.Request) *web.Response {
	spendID, err := requests.ParseRefund(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	gems, err := spends.Refund(r, App(r).ID, spendID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Gems int `json:"gems"`
	}{gems})
}

// SetStars sets a player's star level in a game; only a higher seq applies.
func SetStars(r *web.Request) *web.Response {
	in, err := requests.ParseStars(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	res, err := stars.Apply(r, stars.Set{AppID: App(r).ID, PlayerID: in.PlayerID, Game: in.Game, Stars: in.Stars, Seq: in.Seq})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(res)
}

// Stars is the player's current level per game, for this app's games only.
func Stars(r *web.Request) *web.Response {
	app := App(r)
	game, err := requests.ParseStarsQuery(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	owned, err := db.Select[string](r, `select slug from games where app_id = ?`, app.ID)
	if err != nil {
		return web.Fail(err)
	}
	filter := owned
	if game != "" {
		found := false
		for _, s := range owned {
			found = found || s == game
		}
		if !found {
			return web.Fail(apierr.Forbidden(fmt.Sprintf("Game %s is not one of this app's games", game)))
		}
		filter = []string{game}
	}
	type level struct {
		Game      string      `json:"game"`
		Stars     int         `json:"stars"`
		Best      int         `json:"best"`
		Seq       int64       `json:"seq"`
		UpdatedAt jsjson.Time `json:"updatedAt"`
	}
	out := struct {
		Stars []level `json:"stars"`
	}{Stars: []level{}}
	if len(filter) == 0 {
		return web.JSON(out)
	}
	rows, err := db.Select[models.PlayerStar](r, `select user_id, game, stars, best_stars, paid_best, seq, updated_at from player_stars
		where user_id = ? and game in (?)`, r.PathValue("playerId"), db.In(filter))
	if err != nil {
		return web.Fail(err)
	}
	for _, row := range rows {
		out.Stars = append(out.Stars, level{Game: row.Game, Stars: row.Stars, Best: row.BestStars, Seq: row.Seq, UpdatedAt: jsjson.Time{Time: row.UpdatedAt}})
	}

	return web.JSON(out)
}
