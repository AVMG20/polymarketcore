// Package reporting sends server faults to Rustrak (Sentry-compatible) when
// NUXT_PUBLIC_SENTRY_DSN is set: 5xx responses and panics, which Laravel
// reports through the Errors.Report hook. No IPs, headers, cookies, bodies or
// query strings leave the server: an event carries the error, its stack, the
// method and the path.
package reporting

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	"go.laravel.com/config"
	"go.laravel.com/web"
)

var enabled bool

// Init configures the SDK; without a DSN reporting stays off (dev and tests).
func Init(env *config.Env, production bool) {
	dsn := env.String("NUXT_PUBLIC_SENTRY_DSN", "")
	if dsn == "" {
		return
	}
	environment := env.String("NUXT_PUBLIC_SENTRY_ENVIRONMENT", "")
	if environment == "" {
		environment = "development"
		if production {
			environment = "production"
		}
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:            dsn,
		Environment:    environment,
		SendDefaultPII: false,
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			event.User = sentry.User{}
			if event.Request != nil {
				event.Request = &sentry.Request{Method: event.Request.Method, URL: stripQuery(event.Request.URL)}
			}
			event.Breadcrumbs = nil
			event.ServerName = ""

			return event
		},
	})
	if err != nil {
		slog.Error("reporting: sentry init failed", "error", err)

		return
	}
	enabled = true
}

func stripQuery(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		return u[:i]
	}

	return u
}

// Report sends a failure Laravel reported (5xx, panics, failed ticks).
func Report(ctx context.Context, err error) {
	if !enabled {
		return
	}
	hub := sentry.CurrentHub().Clone()
	hub.WithScope(func(scope *sentry.Scope) {
		if r, ok := ctx.(*web.Request); ok {
			scope.SetTag("method", r.Method)
			scope.SetTag("path", r.URL.Path)
			if route := r.Route().URI; route != "" {
				scope.SetTag("route", route)
			}
		}
		hub.CaptureException(err)
	})
}

// Flush waits for queued events, on shutdown.
func Flush() {
	if enabled {
		sentry.Flush(2 * time.Second)
	}
}
