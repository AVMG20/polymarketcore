// Package admin is the admin session API: every app (create, edit, rotate,
// verify), the player list, admin roles and one-time password reset links.
package admin

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/accounts"
	"app/handlers/devapi"
	"app/ledger"
	"app/readmodel"
	"app/registry"
	"app/requests"
	"app/services"
	"app/stars"
	"app/support/apierr"
)

// Apps lists every app with its games.
func Apps(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	apps, err := registry.ListAppsWithGames(r, "", services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Apps []registry.AppWithGames `json:"apps"`
	}{apps})
}

// StoreApp registers an app owned by the admin (unverified until verified); the key is in this response only.
func StoreApp(r *web.Request) *web.Response {
	admin, err := access.Admin(r)
	if err != nil {
		return web.Fail(err)
	}
	body, err := requests.ParseRegisterApp(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}

	return devapi.Register(r, body, admin.ID, false, http.StatusOK)
}

// UpdateApp edits an app. An admin's disable sticks: the owner can't switch it back on.
func UpdateApp(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	app, err := registry.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if app == nil {
		return web.Fail(apierr.NotFound("App " + id + " not found"))
	}
	body, err := requests.ParseAdminUpdateApp(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	changes := devapi.Changes(body)
	if body.Status != "" {
		disabled := body.Status == "disabled"
		changes.DisabledByAdmin = &disabled
	}
	updated, err := registry.Update(r, app, changes)
	if err != nil {
		return web.Fail(err)
	}
	// Re-enabling a verified app pays what a verification while it was disabled could not (once, by CAS).
	if app.Status != "active" && updated.Status == "active" && updated.Verified {
		if _, err := stars.Verify(r, id); err != nil {
			return web.Fail(err)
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

// RotateKey replaces an app's key; the old one stops working at once.
func RotateKey(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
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

// Verify verifies an app and pays its players' outstanding star bounties (once, however often this runs).
// { publish: true } first makes its draft games public, so they get listed too.
func Verify(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	publish, err := requests.ParseVerify(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	if publish {
		if err := registry.PublishDrafts(r, id); err != nil {
			return web.Fail(err)
		}
	}
	paid, err := stars.Verify(r, id)
	if err != nil {
		return web.Fail(err)
	}
	info, err := registry.Info(r, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		App  registry.AppInfo `json:"app"`
		Paid stars.Paid       `json:"paid"`
	}{info, paid})
}

// ResetLink makes a one-time password reset link for a player (there is no
// email provider): by email, or by id from the player list, which only shows masked emails.
func ResetLink(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	body, err := requests.ParsePasswordReset(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	email := body.Email
	if email == "" {
		email, err = db.SelectOne[string](r, `select email from "user" where id = ?`, body.PlayerID)
		if db.IsNotFound(err) {
			return web.Fail(ledger.ErrPlayerNotFound)
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	link, err := accounts.ResetLink(r, email, services.From(r).HubURL(r.Request))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		URL              string `json:"url"`
		ExpiresInMinutes int    `json:"expiresInMinutes"`
	}{link, int(accounts.ResetTTL.Minutes())})
}

// Players lists players newest first, searched by name or email.
func Players(r *web.Request) *web.Response {
	if _, err := access.Admin(r); err != nil {
		return web.Fail(err)
	}
	q, err := requests.ParseAdminPlayers(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	players, err := readmodel.PlayersForAdmin(r, q.Q, q.Limit, q.Offset, services.From(r).IsAdminEmail)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(players)
}

// SetAdmin makes a player an admin, or a player again. Not yourself (so the
// last admin can't lock everyone out), and not an ADMIN_EMAILS admin.
func SetAdmin(r *web.Request) *web.Response {
	actor, err := access.Admin(r)
	if err != nil {
		return web.Fail(err)
	}
	admin, err := requests.ParseSetAdmin(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	if actor.ID == id {
		return web.Fail(apierr.BadRequest("You can't change your own role"))
	}
	email, err := db.SelectOne[string](r, `select email from "user" where id = ?`, id)
	if db.IsNotFound(err) {
		return web.Fail(ledger.ErrPlayerNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !admin && services.From(r).IsAdminEmail(email) {
		return web.Fail(apierr.BadRequest("Set in ADMIN_EMAILS"))
	}
	role := "player"
	if admin {
		role = "admin"
	}
	if _, err := db.Exec(r, `update "user" set role = ? where id = ?`, role, id); err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Admin bool `json:"admin"`
	}{admin})
}
