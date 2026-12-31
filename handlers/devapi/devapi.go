// Package devapi is the developer API (contract §2a): /api/v1/developer,
// authenticated with a player's developer token. A developer only sees their
// own apps (404 otherwise).
package devapi

import (
	"context"
	"fmt"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/launch"
	"app/registry"
	"app/requests"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

type developerKey struct{}

// Auth authenticates the developer token and rate-limits it (60 per 10 s).
type Auth struct{}

func (Auth) Handle(r *web.Request, next web.Next) *web.Response {
	dev, err := registry.AuthenticateDeveloper(r, r.Header.Get("Authorization"))
	if err != nil {
		return web.Fail(err)
	}
	rule := ratelimit.DeveloperToken
	rule.Label = "this developer token"
	if err := services.From(r).Limiter.Enforce("dev:"+dev.TokenID, rule); err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(context.WithValue(r.Context(), developerKey{}, dev)))
}

// Developer is the player whose token Auth accepted.
func Developer(ctx context.Context) *registry.Developer {
	dev, _ := ctx.Value(developerKey{}).(*registry.Developer)

	return dev
}

type appResponse struct {
	App registry.AppInfo `json:"app"`
}

type keyResponse struct {
	App    registry.AppInfo `json:"app"`
	APIKey string           `json:"apiKey"`
}

func info(r *web.Request, appID string) *web.Response {
	app, err := registry.Info(r, appID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(appResponse{app})
}

// Index lists the developer's apps.
func Index(r *web.Request) *web.Response {
	apps, err := registry.ListApps(r, Developer(r).UserID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Apps []registry.AppInfo `json:"apps"`
	}{apps})
}

// Store registers an app owned by the token's player; the key is in this response only.
func Store(r *web.Request) *web.Response {
	body, err := requests.ParseRegisterApp(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}

	return Register(r, body, Developer(r).UserID, true, http.StatusCreated)
}

// Register registers an app and answers with it and its key; the hub UI and
// the admin pages share it (admins aren't held to the app limit).
func Register(r *web.Request, body requests.RegisterApp, owner string, limit bool, status int) *web.Response {
	var repo *string
	if body.RepoURL != nil {
		repo = *body.RepoURL
	}
	id, key, err := registry.Register(r, registry.NewApp{ID: body.ID, Name: body.Name, BaseURL: body.BaseURL, ReturnURLPrefixes: body.ReturnURLPrefixes,
		RepoURL: repo, OwnerUserID: owner, LimitOwner: limit})
	if err != nil {
		return web.Fail(err)
	}
	app, err := registry.Info(r, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(keyResponse{app, key}).WithStatus(status)
}

// Show is one of the developer's apps.
func Show(r *web.Request) *web.Response {
	app, err := registry.OwnedApp(r, Developer(r).UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}

	return info(r, app.ID)
}

// Update changes name, baseUrl, returnUrlPrefixes or repoUrl.
func Update(r *web.Request) *web.Response {
	app, err := registry.OwnedApp(r, Developer(r).UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	body, err := requests.ParseUpdateApp(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	if _, err := registry.Update(r, app, Changes(body)); err != nil {
		return web.Fail(err)
	}

	return info(r, app.ID)
}

// Changes turns a checked body into registry changes.
func Changes(body requests.UpdateApp) registry.Changes {
	c := registry.Changes{Name: body.Name, BaseURL: body.BaseURL, ReturnURLPrefixes: body.ReturnURLPrefixes, RepoURL: body.RepoURL}
	if body.Status != "" {
		c.Status = &body.Status
	}

	return c
}

// RotateKey issues a new key; the old one stops working at once.
func RotateKey(r *web.Request) *web.Response {
	app, err := registry.OwnedApp(r, Developer(r).UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	key, err := registry.RotateKey(r, app.ID)
	if err != nil {
		return web.Fail(err)
	}
	info, err := registry.Info(r, app.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(keyResponse{info, key})
}

// Destroy disables the app (never deleted: players' stars stay). Its key
// stops working and its games leave the hub; an admin can enable it again.
func Destroy(r *web.Request) *web.Response {
	app, err := registry.OwnedApp(r, Developer(r).UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if app.Status != "disabled" {
		disabled := "disabled"
		if _, err := registry.Update(r, app, registry.Changes{Status: &disabled}); err != nil {
			return web.Fail(err)
		}
	}

	return info(r, app.ID)
}

// Games is the app's games and stars as the hub sees them after the last manifest.
func Games(r *web.Request) *web.Response {
	app, err := registry.OwnedApp(r, Developer(r).UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	info, err := registry.Info(r, app.ID)
	if err != nil {
		return web.Fail(err)
	}
	games, err := registry.DeveloperGames(r, app.ID, services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		App   registry.AppInfo         `json:"app"`
		Games []registry.DeveloperGame `json:"games"`
	}{info, games})
}

// TestLaunch mints a launch token for the token's owner, so an agent can test
// its app without a browser. The owner becomes a connected player; spends and
// sets against them follow the normal rules.
func TestLaunch(r *web.Request) *web.Response {
	dev := Developer(r)
	app, err := registry.OwnedApp(r, dev.UserID, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if app.Status != "active" {
		return web.Fail(apierr.BadRequest(fmt.Sprintf("App %s is disabled", app.ID)))
	}
	game, err := requests.ParseTestLaunch(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	query, args := `select play_path from games where app_id = ? and retired_at is null`, []any{app.ID}
	if game != "" {
		query, args = query+` and slug = ?`, append(args, game)
	}
	playPath, err := db.SelectOne[string](r, query+` order by position asc limit 1`, args...)
	if db.IsNotFound(err) {
		if game != "" {
			return web.Fail(apierr.NotFound(fmt.Sprintf("Game %s is not an active game of app %s", game, app.ID)))
		}
		playPath, err = "/", nil
	}
	if err != nil {
		return web.Fail(err)
	}
	s := services.From(r)
	token, err := s.Keys.For(r, dev.UserID, app.ID, s.HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Token     string `json:"token"`
		URL       string `json:"url"`
		PlayerID  string `json:"playerId"`
		ExpiresIn int    `json:"expiresIn"`
	}{token, app.BaseURL + playPath + "#pnx=" + token, dev.UserID, int(launch.TokenTTL.Seconds())}).WithHeader("Cache-Control", "no-store")
}
