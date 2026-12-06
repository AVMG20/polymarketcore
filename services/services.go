// Package services builds the hub's long-lived dependencies from the
// environment once per process: its public URL, the launch-token keys, the
// rate limiter, presence and the login settings.
package services

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/appurls"
	"app/launch"
	"app/presence"
	"app/readmodel"
	"app/registry"
	"app/support/ratelimit"
)

type Services struct {
	// CoreURL is the hub's public URL (CORE_URL, else BETTER_AUTH_URL), without
	// a trailing slash: the launch-token issuer and the base of absolute links.
	// Empty when neither is set; HubURL then falls back to the request.
	CoreURL string
	// AuthURL is BETTER_AUTH_URL: an https URL makes the session cookie Secure.
	AuthURL string
	// AuthSecret is BETTER_AUTH_SECRET, which signs session cookies.
	AuthSecret string
	// Production is APP_ENV=production: https app URLs and auth rate limits.
	Production bool
	// AdminEmails are always admins (lowercase), whatever their role.
	AdminEmails []string
	// TrustedOrigins are extra origins allowed to post to the cookie API.
	TrustedOrigins []string
	// TrustedHosts are the Host headers the hub answers (see TrustedHostsFor).
	TrustedHosts []string
	// Discord is the Discord login, or nil when not configured.
	Discord *Discord
	// BootstrapApps are the first-party apps from BOOTSTRAP_APPS.
	BootstrapApps []registry.BootstrapApp

	Keys     *launch.Keys
	Limiter  *ratelimit.Limiter
	Presence *presence.Hub
	HTTP     *http.Client
	Sentry   Sentry
}

// Discord holds the OAuth app the hub's /api/auth/callback/discord is registered for.
type Discord struct {
	ClientID     string
	ClientSecret string
}

// Sentry configures error reporting to Rustrak (Sentry-compatible).
type Sentry struct {
	DSN              string
	Environment      string
	TracesSampleRate float64
}

func New(env *config.Env, app *laravel.App) Services {
	production := app.Config().App.Env == config.Production
	core := strings.TrimRight(firstOf(env.String("CORE_URL", ""), env.String("BETTER_AUTH_URL", "")), "/")
	if production && core == "" {
		panic("Set CORE_URL and BETTER_AUTH_URL to the hub's public https URL (see .env.example)")
	}
	if production && env.String("BETTER_AUTH_SECRET", "") == "" && env.String("APP_KEY", "") == "" {
		panic("Set BETTER_AUTH_SECRET: it signs the session cookies (see .env.example)")
	}

	var admins []string
	for _, email := range strings.Split(env.String("ADMIN_EMAILS", ""), ",") {
		if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
			admins = append(admins, email)
		}
	}
	var origins []string
	for _, origin := range strings.Split(env.String("TRUSTED_ORIGINS", ""), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}

	rules := appurls.Rules{Production: production}
	registry.URLRules = rules
	bootstrap, err := registry.ParseBootstrapApps(env.String("BOOTSTRAP_APPS", ""), rules)
	if err != nil {
		panic(err.Error())
	}

	var discord *Discord
	if id, secret := env.String("BETTER_AUTH_DISCORD_CLIENT_ID", ""), env.String("BETTER_AUTH_DISCORD_CLIENT_SECRET", ""); id != "" && secret != "" {
		discord = &Discord{ClientID: id, ClientSecret: secret}
	}

	rate, err := strconv.ParseFloat(env.String("NUXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE", "0.2"), 64)
	if err != nil {
		rate = 0.2
	}
	environment := env.String("NUXT_PUBLIC_SENTRY_ENVIRONMENT", "")
	if environment == "" {
		environment = "development"
		if production {
			environment = "production"
		}
	}

	hub := presence.New()
	hub.Store = &readmodel.PlayStore{}

	return Services{
		CoreURL:        core,
		AuthURL:        strings.TrimRight(env.String("BETTER_AUTH_URL", ""), "/"),
		AuthSecret:     firstOf(env.String("BETTER_AUTH_SECRET", ""), env.String("APP_KEY", "")),
		Production:     production,
		AdminEmails:    admins,
		TrustedOrigins: origins,
		TrustedHosts:   TrustedHostsFor(env.String("CORE_URL", ""), env.String("BETTER_AUTH_URL", ""), origins, env.String("TRUSTED_HOSTS", "")),
		Discord:        discord,
		BootstrapApps:  bootstrap,
		Keys:           &launch.Keys{EnvJWK: env.String("PNX_SIGNING_JWK", "")},
		Limiter:        ratelimit.New(time.Now),
		Presence:       hub,
		HTTP:           &http.Client{Timeout: 15 * time.Second},
		Sentry:         Sentry{DSN: env.String("NUXT_PUBLIC_SENTRY_DSN", ""), Environment: environment, TracesSampleRate: rate},
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// HubURL is the hub's public URL: CORE_URL, else BETTER_AUTH_URL, else the
// request's own origin as the proxy forwards it, else http://localhost:3100.
func (s *Services) HubURL(r *http.Request) string {
	if s.CoreURL != "" {
		return s.CoreURL
	}
	if r != nil {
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

	return "http://localhost:3100"
}

// AuthBase is the origin better-auth built its URLs on: BETTER_AUTH_URL, else
// the hub URL. The Discord redirect URI is AuthBase + /api/auth/callback/discord.
func (s *Services) AuthBase(r *http.Request) string {
	if s.AuthURL != "" {
		return s.AuthURL
	}

	return s.HubURL(r)
}

// SecureCookies reports whether session cookies are Secure (and take the
// __Secure- prefix): when BETTER_AUTH_URL is https, or in production without one.
func (s *Services) SecureCookies() bool {
	if s.AuthURL != "" {
		return strings.HasPrefix(s.AuthURL, "https://")
	}

	return s.Production
}

// IsAdminEmail reports whether email is listed in ADMIN_EMAILS.
func (s *Services) IsAdminEmail(email string) bool {
	email = strings.ToLower(email)
	for _, admin := range s.AdminEmails {
		if admin == email {
			return true
		}
	}

	return false
}

func first(header string) string {
	value, _, _ := strings.Cut(header, ",")

	return strings.TrimSpace(value)
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// TrustedHostsFor is every host the hub answers: bitploy's addresses,
// localhost, the hosts of CORE_URL, BETTER_AUTH_URL and the trusted origins
// (each with its subdomains), and the comma-separated TRUSTED_HOSTS patterns.
func TrustedHostsFor(coreURL, authURL string, origins []string, extra string) []string {
	hosts := []string{"*.bitploy.nl", "localhost", "127.0.0.1", "[::1]"}
	add := func(pattern string) {
		if pattern = strings.ToLower(strings.TrimSpace(pattern)); pattern != "" && !slices.Contains(hosts, pattern) {
			hosts = append(hosts, pattern)
		}
	}
	for _, raw := range append([]string{coreURL, authURL}, origins...) {
		if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Hostname() != "" {
			add(u.Hostname())
			add("*." + u.Hostname())
		}
	}
	for _, pattern := range strings.Split(extra, ",") {
		add(pattern)
	}

	return hosts
}
