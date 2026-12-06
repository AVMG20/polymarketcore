package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/access"
	"app/accounts"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/emblem"
	"app/handlers/me"
	"app/handlers/public"
	"app/models"
	"app/registry"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/apierr"
	"app/support/reporting"
)

func Options() laravel.Options {
	return laravel.Options{
		Configure: configure,
		Routes: laravel.Routes{
			Web:  routes.Web,
			Bare: routes.Bare,
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// bitploy's proxy terminates TLS.
			m.Proxies = []string{"*"}
			// /healthz answers before the host check, so the container's own check passes.
			m.Global.Prepend(public.Health{})
			m.Global.Append(access.RawJSON{})
			m.Replace(middleware.TrustHosts{Hosts: trustedHosts(cfg.App.URL)})
			// The Nuxt hub sent no CORS headers (bar the three public documents
			// that set their own), took input as sent, and guarded cookie writes
			// with its own same-origin rule (access.SameOrigin).
			m.Remove(middleware.HandleCORS{}, middleware.SpoofMethods{}, middleware.TrimStrings{}, middleware.ConvertEmptyStrings{}, middleware.ValidateCSRFToken{})
			// The better-auth session cookie is HMAC-signed, not encrypted.
			m.Replace(middleware.EncryptCookies{Except: accounts.CookieNames})
			m.Web.Append(accounts.Middleware{})
			m.Web.Append(access.SameOrigin{})
			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,
		Head: head.Config{
			Defaults: head.Head{Title: "Polynux", TitleTemplate: "%s"},
		},
		Errors: web.Errors{Render: renderError, Report: reporting.Report},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Commands:   commands.All,
		Register:   register,
		Ticks: []laravel.Tick{
			{
				Name:        "bootstrap-apps",
				Every:       24 * time.Hour,
				Immediately: true,
				When:        onServer,
				Run:         bootstrapApps,
			},
			{
				Name:          "presence-save",
				Every:         time.Minute,
				RunOnShutdown: true,
				When:          onServer,
				Run: func(ctx context.Context) error {
					return services.From(ctx).Presence.Save(ctx)
				},
			},
		},

		Services: laravel.BuildServices(services.New),
	}
}

func onServer(host laravel.Host) bool { return host.Kind == laravel.HostServer }

// configure maps the Nuxt hub's environment onto Laravel's, so production's
// variables keep working: APP_URL from CORE_URL or BETTER_AUTH_URL, the port
// from PORT, the listen address from HOST, and APP_KEY derived from
// BETTER_AUTH_SECRET when it isn't set.
func configure(cfg *config.Config, env *config.Env) {
	if _, ok := env.Lookup("APP_URL"); !ok {
		for _, name := range []string{"CORE_URL", "BETTER_AUTH_URL"} {
			if v := env.String(name, ""); v != "" {
				cfg.App.URL = strings.TrimRight(v, "/")

				break
			}
		}
	}
	if _, ok := env.Lookup("SERVER_PORT"); !ok {
		if port, err := strconv.Atoi(env.String("PORT", "")); err == nil && port > 0 && port < 65536 {
			cfg.Server.Port = port
		}
	}
	if _, ok := env.Lookup("SERVER_HOST"); !ok {
		if host := env.String("HOST", ""); host != "" {
			cfg.Server.Host = host
		}
	}
	if cfg.App.Key == "" {
		if secret := env.String("BETTER_AUTH_SECRET", ""); secret != "" {
			sum := sha256.Sum256([]byte("polynux app key\x00" + secret))
			cfg.App.Key = "base64:" + base64.StdEncoding.EncodeToString(sum[:])
		}
	}
	if _, ok := env.Lookup("DB_MAX_CONNECTIONS"); !ok {
		if n, err := strconv.Atoi(env.String("DATABASE_POOL_MAX", "")); err == nil && n > 0 {
			cfg.Database.MaxConnections = n
		}
	}
	// Pin the session zone so now() and date math agree everywhere.
	cfg.Database.Init = append(cfg.Database.Init, "set timezone to 'UTC'")
	if _, ok := env.Lookup("SESSION_COOKIE"); !ok {
		cfg.Session.Cookie = "pnx_session"
	}
}

// trustedHosts are the hub's own host (and its subdomains) and bitploy's addresses.
func trustedHosts(appURL string) []string {
	hosts := []string{"*.bitploy.nl", "localhost", "127.0.0.1"}
	if u, err := url.Parse(appURL); err == nil && u.Hostname() != "" {
		hosts = append(hosts, u.Hostname(), "*."+u.Hostname())
	}

	return hosts
}

// register runs once the application is built: error reporting, and the avatar
// URLs the registry gives app owners.
func register(app *laravel.Registrar) error {
	reporting.Init(app.Env(), app.Config().App.Env == config.Production)
	registry.AvatarURL = func(ctx context.Context, id string, image, drawn *string) *string {
		return emblem.AvatarURL(services.From(ctx).HubURL(nil), id, image, drawn)
	}

	return nil
}

func share(r *web.Request) (inertia.Props, error) {
	s := services.From(r)
	props := inertia.Props{
		"me": nil,
		"sentry": map[string]any{
			"dsn":              s.Sentry.DSN,
			"environment":      s.Sentry.Environment,
			"tracesSampleRate": s.Sentry.TracesSampleRate,
		},
	}
	if u := models.CurrentUser(r); u != nil {
		loaded, err := me.Load(r, u.ID)
		if err != nil {
			return nil, err
		}
		props["me"] = loaded
	}

	return props, nil
}

// renderError answers every failed request that expects JSON with the h3
// error body clients read today (see apierr). Inertia visits and page loads
// get the Error page.
func renderError(r *web.Request, err error) *web.Response {
	if r.Header.Get("X-Inertia") != "" || !apierr.WantsJSON(r) {
		return nil
	}
	status := web.StatusOf(err)
	message := web.PublicMessage(r, err)
	var data any
	var header http.Header
	if e, ok := errors.AsType[*apierr.Error](err); ok {
		message, data, header = e.Message, e.Data, e.Header
	}
	if status >= 500 {
		message = "Server Error"
	}

	return apierr.Respond(r, status, message, data, header)
}

// bootstrapApps creates the first-party apps in BOOTSTRAP_APPS (created once,
// verified, no owner; never overwritten, so key rotations on /admin/apps stick).
func bootstrapApps(ctx context.Context) error {
	list := services.From(ctx).BootstrapApps
	if len(list) == 0 {
		return nil
	}
	results, err := registry.Bootstrap(ctx, list)
	if err != nil {
		return err
	}
	for id, outcome := range results {
		switch outcome {
		case registry.BootstrapKeyInUse:
			slog.ErrorContext(ctx, "bootstrap app not created: its key already belongs to another app", "app", id)
		case registry.BootstrapCreated:
			slog.InfoContext(ctx, "bootstrap app created (verified)", "app", id)
		}
	}

	return nil
}
