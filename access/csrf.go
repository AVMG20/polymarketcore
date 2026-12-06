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
	if CrossSiteWrite(r.Method, r.URL.Path, r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin"), hubOrigins(r.Request)) {
		return web.Fail(apierr.Forbidden("Cross-site request refused"))
	}

	return next(r)
}

// CrossSiteWrite reports whether a request is a cookie-API write from somewhere other than the hub's own pages.
func CrossSiteWrite(method, path, secFetchSite, origin string, allowed map[string]bool) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	if strings.HasPrefix(path, "/api/v1/") {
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
