// Package myapps lets players manage the apps they registered from the hub
// UI (/settings/developer), with the developer API's rules and limits.
// Admins manage any app here.
package myapps

import (
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/devapi"
	"app/models"
	"app/registry"
	"app/requests"
	"app/services"
	"app/stars"
	"app/support/apierr"
)

// Index lists the signed-in player's apps with their games.
func Index(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	apps, err := registry.ListAppsWithGames(r, u.ID, services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Apps []registry.AppWithGames `json:"apps"`
	}{apps})
}

// Store registers an app (same rules and active-app limit as the developer API).
func Store(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	body, err := requests.ParseRegisterApp(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}

	return devapi.Register(r, body, u.ID, true, http.StatusCreated)
}

// Detail is an app and all its games (drafts and retired included).
type Detail struct {
	App   registry.AppInfo     `json:"app"`
	Games []registry.OwnedGame `json:"games"`
}

func managed(r *web.Request, u *models.User, appID string) (*models.App, error) {
	return registry.ManagedApp(r, u.ID, access.IsAdmin(r, u), appID)
}

// Load builds the detail of an app the player may manage, or 404.
func Load(r *web.Request, u *models.User, appID string) (Detail, error) {
	if _, err := managed(r, u, appID); err != nil {
		return Detail{}, err
	}
	app, err := registry.Info(r, appID)
	if err != nil {
		return Detail{}, err
	}
	games, err := registry.OwnedGames(r, appID, services.From(r).HubURL(nil))
	if err != nil {
		return Detail{}, err
	}

	return Detail{App: app, Games: games}, nil
}

// Show is GET /api/me/apps/:id.
func Show(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	detail, err := Load(r, u, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}

// Update changes the app's details and/or switches it on or off (the owner
// can't switch on one an admin disabled).
func Update(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	body, err := requests.ParseOwnAppUpdate(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	app, err := managed(r, u, id)
	if err != nil {
		return web.Fail(err)
	}
	status := body.Status
	body.Status = ""
	if !body.Empty() {
		if _, err := registry.Update(r, app, devapi.Changes(body)); err != nil {
			return web.Fail(err)
		}
	}
	if status != "" {
		wasOff := app.Status == "disabled"
		app, err := setStatus(r, u, app, status)
		if err != nil {
			return web.Fail(err)
		}
		// Back on and verified: pay what a verification while it was off could not (once, by CAS).
		if wasOff && app.Status == "active" && app.Verified {
			if _, err := stars.Verify(r, id); err != nil {
				return web.Fail(err)
			}
		}
	}
	info, err := registry.Info(r, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		App registry.AppInfo `json:"app"`
	}{info})
}

// setStatus switches an app on or off. An admin's disable of someone else's app sticks.
func setStatus(r *web.Request, u *models.User, app *models.App, status string) (*models.App, error) {
	if app.OwnerUserID != nil && *app.OwnerUserID == u.ID {
		return registry.SetOwnStatus(r, u.ID, app.ID, status)
	}
	disabled := status == "disabled"

	return registry.Update(r, app, registry.Changes{Status: &status, DisabledByAdmin: &disabled})
}

// RotateKey replaces the app's key; the old one stops working at once.
func RotateKey(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	if _, err := managed(r, u, id); err != nil {
		return web.Fail(err)
	}
	key, err := registry.RotateKey(r, id)
	if err != nil {
		return web.Fail(err)
	}
	info, err := registry.Info(r, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		App    registry.AppInfo `json:"app"`
		APIKey string           `json:"apiKey"`
	}{info, key})
}

// UpdateGame changes one of the app's games (visibility, name, tagline, description, icon, cover, video, accent, playPath).
func UpdateGame(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	id, slug := r.PathValue("id"), r.PathValue("slug")
	body, err := requests.ParseOwnedGame(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	app, err := managed(r, u, id)
	if err != nil {
		return web.Fail(err)
	}
	type gameRow struct {
		Visibility string
		RetiredAt  *time.Time
	}
	existing, err := db.SelectOne[gameRow](r, `select visibility, retired_at from games where slug = ? and app_id = ?`, slug, id)
	if db.IsNotFound(err) {
		return web.Fail(apierr.NotFound(fmt.Sprintf("Game %s not found in app %s", slug, id)))
	}
	if err != nil {
		return web.Fail(err)
	}
	if existing.RetiredAt != nil {
		return web.Fail(apierr.BadRequest(fmt.Sprintf("Game %s is retired and cannot be edited", slug)))
	}
	if err := registry.UpdateGame(r, id, slug, registry.GameChanges{Name: body.Name, Tagline: body.Tagline, Description: body.Description,
		PlayPath: body.PlayPath, Icon: body.Icon, Cover: body.Cover, Video: body.Video, Accent: body.Accent, Visibility: body.Visibility}); err != nil {
		return web.Fail(err)
	}
	// Draft to public on an active verified app: pay pending personal-best bounties once.
	if body.Visibility == "public" && existing.Visibility != "public" && app.Verified && app.Status == "active" {
		if _, err := stars.Verify(r, id); err != nil {
			return web.Fail(err)
		}
	}
	games, err := registry.OwnedGames(r, id, services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}
	for _, g := range games {
		if g.Slug == slug {
			return web.JSON(struct {
				Game registry.OwnedGame `json:"game"`
			}{g})
		}
	}

	return web.Fail(apierr.NotFound(fmt.Sprintf("Game %s not found in app %s", slug, id)))
}
