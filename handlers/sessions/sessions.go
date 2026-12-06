// Package sessions signs players up, in and out under /api/auth (where
// better-auth answered before), and runs the Discord login whose callback,
// /api/auth/callback/discord, is registered at Discord.
package sessions

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"

	"app/access"
	"app/accounts"
	"app/models"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

type userResponse struct {
	User struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Email string  `json:"email"`
		Image *string `json:"image"`
	} `json:"user"`
}

func signedIn(r *web.Request, user models.User) *web.Response {
	cookie, err := accounts.StartSession(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	var out userResponse
	out.User.ID, out.User.Name, out.User.Email, out.User.Image = user.ID, user.Name, user.Email, user.Image

	return web.JSON(out).WithCookie(cookie).WithHeader("Cache-Control", "no-store")
}

// limit applies better-auth's production limit on sign-in, sign-up and
// password changes: 3 per 10 s per IP and path.
func limit(r *web.Request) error {
	s := services.From(r)
	if !s.Production {
		return nil
	}
	rule := ratelimit.Auth
	rule.Label = "this address"

	return s.Limiter.Enforce("auth:"+r.IP()+":"+r.URL.Path, rule)
}

func fields(r *web.Request) map[string]any {
	body, _ := access.Body(r).(map[string]any)
	if body == nil {
		body = map[string]any{}
	}

	return body
}

func text(body map[string]any, key string) string {
	s, _ := body[key].(string)

	return s
}

// SignUp creates a credential account and signs the player in.
func SignUp(r *web.Request) *web.Response {
	if err := limit(r); err != nil {
		return web.Fail(err)
	}
	body := fields(r)
	var image *string
	if v, ok := body["image"].(string); ok {
		image = &v
	}
	user, err := accounts.SignUp(r, text(body, "name"), text(body, "email"), text(body, "password"), image)
	if err != nil {
		return web.Fail(err)
	}

	return signedIn(r, user)
}

// SignIn checks an email and password and signs the player in.
func SignIn(r *web.Request) *web.Response {
	if err := limit(r); err != nil {
		return web.Fail(err)
	}
	body := fields(r)
	user, err := accounts.SignIn(r, text(body, "email"), text(body, "password"))
	if err != nil {
		return web.Fail(err)
	}

	return signedIn(r, user)
}

// SignOut ends the session.
func SignOut(r *web.Request) *web.Response {
	cookie, err := accounts.EndSession(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Success bool `json:"success"`
	}{true}).WithCookie(cookie)
}

// GetSession is the signed-in player (or null), as better-auth's get-session answered.
func GetSession(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return web.JSON(nil)
	}
	var out userResponse
	out.User.ID, out.User.Name, out.User.Email, out.User.Image = u.ID, u.Name, u.Email, u.Image

	return web.JSON(out)
}

// ChangePassword checks the current password, stores the new one and signs
// the player's other sessions out.
func ChangePassword(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := limit(r); err != nil {
		return web.Fail(err)
	}
	body := fields(r)
	if err := accounts.ChangePassword(r, u.ID, text(body, "currentPassword"), text(body, "newPassword")); err != nil {
		return web.Fail(err)
	}
	if err := accounts.RevokeSessions(r, u.ID, accounts.CurrentToken(r)); err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Status bool `json:"status"`
	}{true})
}

// ResetPassword uses a one-time reset link; it signs the player out everywhere.
func ResetPassword(r *web.Request) *web.Response {
	body := fields(r)
	token := text(body, "token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if err := accounts.ResetPassword(r, token, text(body, "newPassword")); err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Status bool `json:"status"`
	}{true})
}

// UpdateUser sets the player's name and avatar URL.
func UpdateUser(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	body := fields(r)
	var name *string
	if v, ok := body["name"]; ok {
		s, isString := v.(string)
		if !isString {
			return web.Fail(apierr.BadRequest("Name is required"))
		}
		name = &s
	}
	var image *string
	_, setImage := body["image"]
	if s, ok := body["image"].(string); ok {
		image = &s
	}
	if err := accounts.UpdateProfile(r, u.ID, name, image, setImage); err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Status bool `json:"status"`
	}{true})
}

// Accounts lists the player's linked login methods.
func Accounts(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	providers, err := accounts.Providers(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	type account struct {
		ProviderID string `json:"providerId"`
	}
	out := make([]account, len(providers))
	for i, p := range providers {
		out[i] = account{p}
	}

	return web.JSON(out)
}

// SignInSocial starts a Discord login as better-auth's POST /sign-in/social
// did: { provider: "discord", callbackURL } answers { url, redirect: true },
// and the client sends the browser to url.
func SignInSocial(r *web.Request) *web.Response {
	body := fields(r)
	if text(body, "provider") != "discord" {
		return web.Fail(apierr.NotFound("Provider not found"))
	}

	return startDiscord(r, nil, access.SafeRedirect(text(body, "callbackURL")), false)
}

// LinkSocial starts linking Discord to the signed-in player (better-auth's POST /link-social).
func LinkSocial(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	body := fields(r)
	if text(body, "provider") != "discord" {
		return web.Fail(apierr.NotFound("Provider not found"))
	}
	callback := text(body, "callbackURL")
	if callback == "" {
		callback = "/settings"
	}

	return startDiscord(r, u, access.SafeRedirect(callback), false)
}

// Discord is the same start as a plain link: GET /api/auth/sign-in/discord?callbackURL=.
func Discord(r *web.Request) *web.Response {
	return startDiscord(r, nil, access.SafeRedirect(r.URL.Query().Get("callbackURL")), true)
}

func startDiscord(r *web.Request, link *models.User, callback string, redirect bool) *web.Response {
	s := services.From(r)
	if s.Discord == nil {
		return web.Fail(apierr.NotFound("Provider not found"))
	}
	authorize, pending := accounts.StartDiscord(s.Discord, s.AuthBase(r.Request), callback, link)
	r.Session().Put(accounts.PendingKey, pending)
	if redirect {
		return web.Redirect(authorize)
	}

	return web.JSON(struct {
		URL      string `json:"url"`
		Redirect bool   `json:"redirect"`
	}{authorize, true})
}

// DiscordCallback receives Discord's redirect at /api/auth/callback/discord.
func DiscordCallback(r *web.Request) *web.Response {
	s := services.From(r)
	if s.Discord == nil {
		return web.Fail(apierr.NotFound("Discord login is not configured"))
	}
	pending, _ := r.Session().Value[accounts.Pending](accounts.PendingKey)
	r.Session().Forget(accounts.PendingKey)
	failTo := "/login"
	if pending.LinkUserID != "" {
		failTo = "/settings"
	}
	fail := func(err error) *web.Response {
		code := err.Error()
		if !isKnown(err) {
			slog.ErrorContext(r, "discord login failed", "error", err)
			code = "unable_to_get_user_info"
		}

		return web.Redirect(failTo + "?error=" + url.QueryEscape(code))
	}

	profile, err := accounts.FinishDiscord(r, s, pending, r.URL.Query(), s.AuthBase(r.Request))
	if err != nil {
		return fail(err)
	}
	callback := access.SafeRedirect(pending.CallbackURL)
	if pending.LinkUserID != "" {
		if err := accounts.LinkDiscord(r, pending, profile); err != nil {
			return fail(err)
		}

		return web.Redirect(callback)
	}
	user, _, err := accounts.DiscordUser(r, profile)
	if err != nil {
		return fail(err)
	}
	cookie, err := accounts.StartSession(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(callback).WithCookie(cookie).WithStatus(http.StatusFound)
}

func isKnown(err error) bool {
	for _, known := range []error{accounts.ErrState, accounts.ErrDenied, accounts.ErrNoEmail, accounts.ErrNotLinked, accounts.ErrUnableToLink, accounts.ErrEmailMismatch, accounts.ErrLinkedElsewhere} {
		if errors.Is(err, known) {
			return true
		}
	}

	return strings.HasPrefix(err.Error(), "Name ")
}
