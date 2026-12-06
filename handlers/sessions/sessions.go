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
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/accounts"
	"app/models"
	"app/services"
	"app/support/apierr"
	"app/support/check"
	"app/support/clientip"
	"app/support/jsjson"
	"app/support/ratelimit"
)

// authUser is better-auth's user object: its fields, then the hub's extra
// ones (gems, role, claimedThrough), then the id.
type authUser struct {
	Name           string      `json:"name"`
	Email          string      `json:"email"`
	EmailVerified  bool        `json:"emailVerified"`
	Image          *string     `json:"image"`
	CreatedAt      jsjson.Time `json:"createdAt"`
	UpdatedAt      jsjson.Time `json:"updatedAt"`
	Gems           int         `json:"gems"`
	Role           string      `json:"role"`
	ClaimedThrough *string     `json:"claimedThrough"`
	ID             string      `json:"id"`
}

func toAuthUser(u models.User) authUser {
	return authUser{
		Name: u.Name, Email: u.Email, EmailVerified: u.EmailVerified, Image: u.Image,
		CreatedAt: jsjson.Time{Time: u.CreatedAt}, UpdatedAt: jsjson.Time{Time: u.UpdatedAt},
		Gems: u.Gems, Role: u.Role, ClaimedThrough: u.ClaimedThrough, ID: u.ID,
	}
}

func reload(r *web.Request, id string) (models.User, error) {
	return db.SelectOne[models.User](r, `select `+models.UserColumns+` from "user" u where u.id = ?`, id)
}

// startSession signs the player in and returns the cookie and the session token.
func startSession(r *web.Request, userID string) (*http.Cookie, string, error) {
	cookie, err := accounts.StartSession(r, userID)
	if err != nil {
		return nil, "", err
	}
	value, _ := url.PathUnescape(cookie.Value)
	token, _, _ := strings.Cut(value, ".")

	return cookie, token, nil
}

// limit applies better-auth's production limit on sign-in, sign-up and
// password changes: 3 per 10 s per IP and path.
func limit(r *web.Request) error {
	s := services.From(r)
	if !s.Production {
		return nil
	}
	// Without a client address there is no fair bucket: skip rather than share one.
	ip := clientip.Of(r.Request)
	if ip == "" {
		return nil
	}
	rule := ratelimit.Auth
	rule.Label = "this address"
	if err := s.Limiter.Enforce("auth:"+ip+":"+r.URL.Path, rule); err != nil {
		e, _ := errors.AsType[*apierr.Error](err)
		retry := "10"
		if e != nil {
			retry = e.Header.Get("Retry-After")
		}

		return &authError{Status: http.StatusTooManyRequests, Message: "Too many requests. Please try again later.", Header: http.Header{"X-Retry-After": {retry}}}
	}

	return nil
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
		return fail(err)
	}
	body := fields(r)
	if err := validate(body, field{"name", isString}, field{"email", isEmail}, field{"password", isString}, field{"image", optionalString}); err != nil {
		return fail(err)
	}
	var image *string
	if v, ok := body["image"].(string); ok {
		image = &v
	}
	user, err := accounts.SignUp(r, text(body, "name"), text(body, "email"), text(body, "password"), image)
	if err != nil {
		return fail(err)
	}
	cookie, token, err := startSession(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Token string   `json:"token"`
		User  authUser `json:"user"`
	}{token, toAuthUser(user)}).WithCookie(cookie)
}

// SignIn checks an email and password and signs the player in.
func SignIn(r *web.Request) *web.Response {
	if err := limit(r); err != nil {
		return fail(err)
	}
	body := fields(r)
	if err := validate(body, field{"email", isString}, field{"password", isString}); err != nil {
		return fail(err)
	}
	if _, err := check.Root(text(body, "email")).String("", check.Email()); err != nil {
		return fail(&authError{Status: http.StatusBadRequest, Message: "Invalid email"})
	}
	user, err := accounts.SignIn(r, text(body, "email"), text(body, "password"))
	if err != nil {
		return fail(err)
	}
	cookie, token, err := startSession(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Redirect bool     `json:"redirect"`
		Token    string   `json:"token"`
		User     authUser `json:"user"`
	}{false, token, toAuthUser(user)}).WithCookie(cookie)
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

// GetSession is the session and its player (or null), as better-auth's get-session answered.
func GetSession(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	token := accounts.CurrentToken(r)
	if u == nil || token == "" {
		return web.JSON(nil)
	}
	type session struct {
		ExpiresAt jsjson.Time `json:"expiresAt"`
		Token     string      `json:"token"`
		CreatedAt jsjson.Time `json:"createdAt"`
		UpdatedAt jsjson.Time `json:"updatedAt"`
		IPAddress *string     `json:"ipAddress"`
		UserAgent *string     `json:"userAgent"`
		UserID    string      `json:"userId"`
		ID        string      `json:"id"`
	}
	row, err := db.SelectOne[session](r, `select expires_at, token, created_at, updated_at, ip_address, user_agent, user_id, id from session where token = ?`, token)
	if db.IsNotFound(err) {
		return web.JSON(nil)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Session session  `json:"session"`
		User    authUser `json:"user"`
	}{row, toAuthUser(*u)})
}

// ChangePassword checks the current password and stores the new one. With
// revokeOtherSessions (which the hub's settings page sends) every session
// ends and a new one starts, as in better-auth.
func ChangePassword(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return fail(errUnauthorized)
	}
	if err := limit(r); err != nil {
		return fail(err)
	}
	body := fields(r)
	if err := validate(body, field{"newPassword", isString}, field{"currentPassword", isString}, field{"revokeOtherSessions", optionalBool}); err != nil {
		return fail(err)
	}
	if err := accounts.ChangePassword(r, u.ID, text(body, "currentPassword"), text(body, "newPassword")); err != nil {
		return fail(err)
	}
	user, err := reload(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	if revoke, _ := body["revokeOtherSessions"].(bool); !revoke {
		return web.JSON(struct {
			Token *string  `json:"token"`
			User  authUser `json:"user"`
		}{nil, toAuthUser(user)})
	}
	if err := accounts.RevokeSessions(r, u.ID, ""); err != nil {
		return web.Fail(err)
	}
	cookie, token, err := startSession(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Token *string  `json:"token"`
		User  authUser `json:"user"`
	}{&token, toAuthUser(user)}).WithCookie(cookie)
}

// ResetPassword uses a one-time reset link; it signs the player out everywhere.
func ResetPassword(r *web.Request) *web.Response {
	body := fields(r)
	if err := validate(body, field{"newPassword", isString}, field{"token", optionalString}); err != nil {
		return fail(err)
	}
	token := text(body, "token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if err := accounts.ResetPassword(r, token, text(body, "newPassword")); err != nil {
		return fail(err)
	}

	return web.JSON(struct {
		Status bool `json:"status"`
	}{true})
}

// UpdateUser sets the player's name and avatar URL.
func UpdateUser(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return fail(errUnauthorized)
	}
	body := fields(r)
	if len(body) == 0 {
		return fail(&authError{Status: http.StatusBadRequest, Message: "No fields to update", NoCode: true})
	}
	var name *string
	if v, ok := body["name"]; ok {
		s, isString := v.(string)
		if !isString {
			return fail(apierr.BadRequest("Name is required"))
		}
		name = &s
	}
	var image *string
	_, setImage := body["image"]
	if s, ok := body["image"].(string); ok {
		image = &s
	}
	if err := accounts.UpdateProfile(r, u.ID, name, image, setImage); err != nil {
		return fail(err)
	}

	return web.JSON(struct {
		Status bool `json:"status"`
	}{true})
}

// Accounts lists the player's linked login methods, as better-auth's list-accounts did.
func Accounts(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return fail(errUnauthorized)
	}
	type row struct {
		AccountID  string
		ProviderID string
		UserID     string
		CreatedAt  time.Time
		UpdatedAt  time.Time
		ID         string
		Scope      *string
	}
	rows, err := db.Select[row](r, `select account_id, provider_id, user_id, created_at, updated_at, id, scope from account where user_id = ? order by created_at`, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	type account struct {
		AccountID  string      `json:"accountId"`
		ProviderID string      `json:"providerId"`
		UserID     string      `json:"userId"`
		CreatedAt  jsjson.Time `json:"createdAt"`
		UpdatedAt  jsjson.Time `json:"updatedAt"`
		ID         string      `json:"id"`
		Scopes     []string    `json:"scopes"`
	}
	out := make([]account, len(rows))
	for i, a := range rows {
		scopes := []string{}
		if a.Scope != nil && *a.Scope != "" {
			scopes = strings.Split(*a.Scope, ",")
		}
		out[i] = account{a.AccountID, a.ProviderID, a.UserID, jsjson.Time{Time: a.CreatedAt}, jsjson.Time{Time: a.UpdatedAt}, a.ID, scopes}
	}

	return web.JSON(out)
}

// SignInSocial starts a Discord login as better-auth's POST /sign-in/social
// did: { provider: "discord", callbackURL } answers { url, redirect: true },
// and the client sends the browser to url.
func SignInSocial(r *web.Request) *web.Response {
	body := fields(r)
	if err := validate(body, field{"provider", isProvider}); err != nil {
		return fail(err)
	}
	if text(body, "provider") != "discord" {
		return fail(errNoProvider)
	}

	return startDiscord(r, nil, access.SafeRedirect(text(body, "callbackURL")), false)
}

// LinkSocial starts linking Discord to the signed-in player (better-auth's POST /link-social).
func LinkSocial(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return fail(errUnauthorized)
	}
	body := fields(r)
	if err := validate(body, field{"provider", isProvider}); err != nil {
		return fail(err)
	}
	if text(body, "provider") != "discord" {
		return fail(errNoProvider)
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
		return fail(errNoProvider)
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
