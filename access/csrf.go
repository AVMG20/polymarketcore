package access

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/services"
	"app/support/apierr"
	"app/support/whatwg"
)

// SameOrigin refuses writes to the cookie-authenticated API from other sites.
// Games run on other origins, some on the hub's own site (*.avmg.nl), where
// the SameSite=Lax session cookie still rides along on a POST: without this a
// game page could verify its own app or rotate keys through an admin's
// session. A write must come from the hub's own pages: Sec-Fetch-Site
// same-origin (or none), or, from browsers that don't send it, an Origin the
// hub trusts. A request with neither header is not from a browser and carries
// no ambient cookie risk. /api/v1 takes bearer tokens, never cookies.
type SameOrigin struct{}

func (SameOrigin) Handle(r *web.Request, next web.Next) *web.Response {
	if strings.HasPrefix(r.URL.Path, "/api/auth/") {
		if message := AuthOriginRefused(AuthWrite{
			Method:       r.Method,
			Path:         r.URL.Path,
			HasCookie:    r.Header.Get("Cookie") != "",
			Origin:       r.Header.Get("Origin"),
			Referer:      r.Header.Get("Referer"),
			SecFetchSite: r.Header.Get("Sec-Fetch-Site"),
			SecFetchMode: r.Header.Get("Sec-Fetch-Mode"),
			SecFetchDest: r.Header.Get("Sec-Fetch-Dest"),
			Self:         requestOrigin(r.Request),
		}, hubOrigins(r.Request)); message != "" {
			return web.Fail(apierr.Forbidden(message))
		}

		return next(r)
	}
	if CrossSiteWrite(r.Method, r.URL.Path, r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin"), hubOrigins(r.Request)) {
		return web.Fail(apierr.Forbidden("Cross-site request refused"))
	}

	return next(r)
}

// CrossSiteWrite reports whether a request is a cookie-API write from somewhere other than the hub's own pages.
// /api/auth has better-auth's own origin check (AuthOriginRefused); /api/v1 takes bearer tokens, never cookies.
func CrossSiteWrite(method, path, secFetchSite, origin string, allowed map[string]bool) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	path, _, _ = strings.Cut(path, "?")
	if !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/v1/") || strings.HasPrefix(path, "/api/auth/") {
		return false
	}
	if secFetchSite != "" {
		return secFetchSite != "same-origin" && secFetchSite != "none"
	}
	if origin != "" {
		return !allowed[origin]
	}

	return false
}

// AuthWrite is what better-auth's origin check looked at.
type AuthWrite struct {
	Method, Path                             string
	HasCookie                                bool
	Origin, Referer                          string
	SecFetchSite, SecFetchMode, SecFetchDest string
	// Self is the hub's own origin as the request reached it.
	Self string
}

// AuthOriginRefused is better-auth's origin check on /api/auth writes, and
// its message ("" when the request passes): a write that carries cookies
// must come from a trusted Origin (or Referer); the email sign-in and
// sign-up also refuse a cross-site form navigation and check any browser
// origin when no cookie is sent yet.
func AuthOriginRefused(w AuthWrite, allowed map[string]bool) string {
	switch strings.ToUpper(w.Method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return ""
	}
	validate := func() string {
		candidate := w.Origin
		if candidate == "" {
			candidate = w.Referer
		}
		if w.Origin == "null" && w.SecFetchSite == "same-origin" {
			candidate = w.Self
		}
		if candidate == "" || candidate == "null" {
			return "Missing or null Origin"
		}
		if !allowed[originOf(candidate)] {
			return "Invalid origin"
		}

		return ""
	}
	if w.HasCookie {
		return validate()
	}
	if w.Path != "/api/auth/sign-in/email" && w.Path != "/api/auth/sign-up/email" {
		return ""
	}
	if w.SecFetchSite != "" || w.SecFetchMode != "" || w.SecFetchDest != "" {
		if w.SecFetchSite == "cross-site" && w.SecFetchMode == "navigate" {
			return "Cross-site navigation login blocked. This request appears to be a CSRF attack."
		}

		return validate()
	}
	if w.Origin != "" || w.Referer != "" {
		return validate()
	}

	return ""
}

func hubOrigins(r *http.Request) map[string]bool {
	s := services.From(r.Context())
	origins := map[string]bool{}
	add := func(raw string) {
		if o := originOf(raw); o != "" {
			origins[o] = true
		}
	}
	add(requestOrigin(r))
	add(s.AuthURL)
	add(s.CoreURL)
	for _, o := range s.TrustedOrigins {
		add(o)
	}
	if !s.Production {
		add("http://localhost:3100")
		add("http://127.0.0.1:3100")
	}

	return origins
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := first(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}
	host := r.Host
	if forwarded := first(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}

	return scheme + "://" + host
}

func first(header string) string {
	value, _, _ := strings.Cut(header, ",")

	return strings.TrimSpace(value)
}

func originOf(raw string) string {
	u, err := whatwg.Parse(raw)
	if err != nil {
		return ""
	}

	return u.Origin()
}

// TrustedOrigin reports whether a browser Origin belongs to the hub (its own
// origin, BETTER_AUTH_URL, CORE_URL or TRUSTED_ORIGINS), for the presence socket.
func TrustedOrigin(r *http.Request, origin string) bool {
	return hubOrigins(r)[origin]
}
