// Package access answers who is asking: the signed-in player, admins, and
// the middleware that keeps pages for players, guests or admins only.
package access

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/models"
	"app/readmodel"
	"app/services"
	"app/support/apierr"
	"app/support/check"
)

// IsAdmin reports whether a player is an admin: role admin or an email in ADMIN_EMAILS.
func IsAdmin(ctx context.Context, u *models.User) bool {
	return u != nil && (u.Role == "admin" || services.From(ctx).IsAdminEmail(u.Email))
}

// Role is the effective role, with ADMIN_EMAILS applied.
func Role(r *web.Request, u *models.User) string {
	if IsAdmin(r, u) {
		return "admin"
	}

	return "player"
}

// ErrUnauthorized is the 401 of the session API.
var ErrUnauthorized = apierr.Unauthorized("Unauthorized")

// User is the signed-in player, or ErrUnauthorized.
func User(r *web.Request) (*models.User, error) {
	if u := models.CurrentUser(r); u != nil {
		return u, nil
	}

	return nil, ErrUnauthorized
}

// Admin is the signed-in admin, or 401/403.
func Admin(r *web.Request) (*models.User, error) {
	u, err := User(r)
	if err != nil {
		return nil, err
	}
	if !IsAdmin(r, u) {
		return nil, apierr.Forbidden("Forbidden")
	}

	return u, nil
}

// Viewer is the signed-in viewer for read models, or nil.
func Viewer(r *web.Request) *readmodel.Viewer {
	u := models.CurrentUser(r)
	if u == nil {
		return nil
	}

	return &readmodel.Viewer{ID: u.ID, Admin: IsAdmin(r, u)}
}

// Body decodes the JSON body the way h3 did (see check.Body).
func Body(r *web.Request) any {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))

	return check.Body(raw, r.Header.Get("Content-Type"))
}

// Query is the query string as zod saw it.
func Query(r *web.Request) any {
	values := r.URL.Query()
	out := map[string]any{}
	for key, list := range values {
		if len(list) == 1 {
			out[key] = list[0]

			continue
		}
		items := make([]any, len(list))
		for i, v := range list {
			items[i] = v
		}
		out[key] = items
	}

	return out
}

var unsafeRedirect = regexp.MustCompile(`[\s\x00-\x1f\x7f\\]`)

// SafeRedirect is an in-app path to continue to after login, or "/".
// Absolute and protocol-relative URLs and any whitespace or control character
// are refused (browsers strip tabs, so "/\t/evil.com" would become //evil.com).
func SafeRedirect(raw string) string {
	if !strings.HasPrefix(raw, "/") || unsafeRedirect.MatchString(raw) || strings.HasPrefix(raw, "//") {
		return "/"
	}

	return raw
}

// Players keeps a page for signed-in players: guests go to /login and come back afterwards.
type Players struct{}

func (Players) Handle(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r) == nil {
		return toLogin(r)
	}

	return next(r)
}

// Admins keeps a page for admins: guests log in first, players go home.
type Admins struct{}

func (Admins) Handle(r *web.Request, next web.Next) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return toLogin(r)
	}
	if !IsAdmin(r, u) {
		return web.Redirect("/")
	}

	return next(r)
}

// Guests keeps the login pages for signed-out visitors: players continue to ?redirect.
type Guests struct{}

func (Guests) Handle(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r) == nil {
		return next(r)
	}
	target := SafeRedirect(r.URL.Query().Get("redirect"))
	if strings.HasPrefix(target, "/connect") {
		return inertia.Location(target)
	}

	return web.Redirect(target)
}

func toLogin(r *web.Request) *web.Response {
	back := strings.ReplaceAll(url.QueryEscape(r.URL.RequestURI()), "%2F", "/")

	return web.Redirect("/login?redirect=" + back).WithStatus(http.StatusFound)
}

// TrustHosts refuses Host headers the hub doesn't answer to (services.TrustedHosts),
// so links and redirects are never built from a forged host.
type TrustHosts struct{}

func (TrustHosts) Handle(r *web.Request, next web.Next) *web.Response {
	return middleware.TrustHosts{Hosts: services.From(r).TrustedHosts}.Handle(r, next)
}
