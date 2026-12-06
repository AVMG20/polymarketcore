package access

import "testing"

var hub = map[string]bool{"https://core.avmg.nl": true}

func TestCrossSiteWrite(t *testing.T) {
	cases := []struct {
		name                       string
		method, path, site, origin string
		want                       bool
	}{
		// Reads and the hub's own writes go through.
		{"read from anywhere", "GET", "/api/me", "cross-site", "", false},
		{"same-origin write", "POST", "/api/gems/claim", "same-origin", "", false},
		{"trusted origin write", "POST", "/api/gems/claim", "", "https://core.avmg.nl", false},
		// Writes from a game on the same site or another site are refused.
		{"same-site game", "POST", "/api/admin/apps/x/verify", "same-site", "https://casino.avmg.nl", true},
		{"cross-site delete", "DELETE", "/api/developer/tokens/1", "cross-site", "", true},
		{"untrusted origin", "PATCH", "/api/admin/apps/x", "", "https://casino.avmg.nl", true},
		{"null origin", "POST", "/api/gems/claim", "", "null", true},
		// Bearer and better-auth routes and non-browser clients are left alone.
		{"bearer api", "POST", "/api/v1/gems/spend", "cross-site", "", false},
		{"auth api", "POST", "/api/auth/sign-in/email", "cross-site", "", false},
		{"no browser headers", "POST", "/api/gems/claim", "", "", false},
	}
	for _, c := range cases {
		if got := CrossSiteWrite(c.method, c.path, c.site, c.origin, hub); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAuthOriginRefused(t *testing.T) {
	cases := []struct {
		name string
		w    AuthWrite
		want string
	}{
		{"get", AuthWrite{Method: "GET", Path: "/api/auth/get-session", HasCookie: true}, ""},
		{"cookie write from the hub", AuthWrite{Method: "POST", Path: "/api/auth/sign-out", HasCookie: true, Origin: "https://core.avmg.nl"}, ""},
		{"cookie write via referer", AuthWrite{Method: "POST", Path: "/api/auth/sign-out", HasCookie: true, Referer: "https://core.avmg.nl/settings"}, ""},
		{"cookie write from a game", AuthWrite{Method: "POST", Path: "/api/auth/sign-out", HasCookie: true, Origin: "https://casino.avmg.nl"}, "Invalid origin"},
		{"cookie write without origin", AuthWrite{Method: "POST", Path: "/api/auth/change-password", HasCookie: true}, "Missing or null Origin"},
		{"null origin same-origin", AuthWrite{Method: "POST", Path: "/api/auth/sign-out", HasCookie: true, Origin: "null", SecFetchSite: "same-origin", Self: "https://core.avmg.nl"}, ""},
		{"first login from a script", AuthWrite{Method: "POST", Path: "/api/auth/sign-in/email"}, ""},
		{"first login cross-site form", AuthWrite{Method: "POST", Path: "/api/auth/sign-in/email", SecFetchSite: "cross-site", SecFetchMode: "navigate"}, "Cross-site navigation login blocked. This request appears to be a CSRF attack."},
		{"first login from a game", AuthWrite{Method: "POST", Path: "/api/auth/sign-up/email", SecFetchSite: "cross-site", SecFetchMode: "cors", Origin: "https://evil.example"}, "Invalid origin"},
		{"first login from the hub", AuthWrite{Method: "POST", Path: "/api/auth/sign-up/email", SecFetchSite: "same-origin", SecFetchMode: "cors", Origin: "https://core.avmg.nl"}, ""},
		{"other auth write without cookie", AuthWrite{Method: "POST", Path: "/api/auth/sign-in/social", Origin: "https://evil.example"}, ""},
	}
	for _, c := range cases {
		if got := AuthOriginRefused(c.w, hub); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
