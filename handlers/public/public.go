// Package public serves the hub's public, cookieless documents: the JWKS,
// the developer guide, llms.txt, the reference game's files, the OpenAPI spec,
// player emblems and the health check.
package public

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/economy"
	"app/emblem"
	"app/examples"
	"app/resources"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

// JWKS is /.well-known/jwks.json: the launch-token keys. Cache-friendly.
func JWKS(r *web.Request) *web.Response {
	doc, err := services.From(r).Keys.JWKS(r)
	if err != nil {
		return web.Fail(err)
	}
	res := web.JSON(nil)
	res.Body = doc

	return res.WithHeader("Cache-Control", "public, max-age=300").WithHeader("Access-Control-Allow-Origin", "*")
}

var placeholder = regexp.MustCompile(`\{\{([A-Z_]+)\}\}`)

// Guide fills the developer guide for a hub URL; an unknown placeholder is a bug.
func Guide(hubURL string) (string, error) {
	return renderGuide(resources.Guide, hubURL)
}

func renderGuide(template, hubURL string) (string, error) {
	values := map[string]string{
		"HUB":                        strings.TrimRight(hubURL, "/"),
		"STARTER_GEMS":               strconv.Itoa(economy.StarterGems),
		"DAILY_GEMS":                 strconv.Itoa(economy.DailyGems),
		"CLAIM_CAP_GEMS":             strconv.Itoa(economy.ClaimCapGems),
		"UNVERIFIED_DAILY_SPEND_CAP": strconv.Itoa(economy.UnverifiedDailySpendCap),
		"MAX_DEVELOPER_APPS":         strconv.Itoa(economy.MaxDeveloperApps),
		"RATE_APP_VERIFIED":          strconv.Itoa(ratelimit.VerifiedApp.Limit),
		"RATE_APP_UNVERIFIED":        strconv.Itoa(ratelimit.UnverifiedApp.Limit),
		"RATE_DEV":                   strconv.Itoa(ratelimit.DeveloperToken.Limit),
	}
	var missing string
	out := placeholder.ReplaceAllStringFunc(template, func(match string) string {
		key := match[2 : len(match)-2]
		value, ok := values[key]
		if !ok {
			missing = match
		}

		return value
	})
	if missing != "" {
		return "", fmt.Errorf("developer guide: unknown placeholder %s", missing)
	}

	return out, nil
}

// DevelopersMD is /developers.md: the guide as Markdown, for coding agents.
func DevelopersMD(r *web.Request) *web.Response {
	guide, err := Guide(services.From(r).HubURL(r.Request))
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(guide).WithHeader("Content-Type", "text/markdown; charset=utf-8").WithHeader("Cache-Control", "public, max-age=300")
}

// LLMs is /llms.txt: where an agent finds the docs.
func LLMs(r *web.Request) *web.Response {
	hub := services.From(r).HubURL(r.Request)

	return web.Text(`# Polynux

> Play-money gaming hub. Connect your own game: players open it from the hub, it spends their gems and sets their star level (0-10).

## Docs

- [Developer guide](` + hub + `/developers.md): the full integration, curl sequence first, written for coding agents
- [OpenAPI 3.1](` + hub + `/api/v1/openapi.json): every /api/v1 endpoint (developer token and app key)
- [Reference game server](` + hub + `/developers/hello-game/server.ts): Bun + jose, no framework
- [Reference game page](` + hub + `/developers/hello-game/index.html)
- [MCP server](` + hub + `/mcp): report bugs and ideas on games, and read, answer and close the feedback on your own games (streamable HTTP, developer token)
- [JWKS](` + hub + `/.well-known/jwks.json): launch token keys
`)
}

var helloGameTypes = map[string]string{
	"server.ts":  "text/plain; charset=utf-8",
	"index.html": "text/plain; charset=utf-8",
	"README.md":  "text/markdown; charset=utf-8",
}

// HelloGame serves the reference game's source raw.
func HelloGame(r *web.Request) *web.Response {
	name := r.PathValue("file")
	kind, ok := helloGameTypes[name]
	if !ok {
		return web.Fail(apierr.NotFound("Not found"))
	}
	text, err := examples.HelloGame.ReadFile("hello-game/" + name)
	if err != nil {
		return web.Fail(apierr.NotFound("Not found"))
	}

	return web.Text(string(text)).WithHeader("Content-Type", kind).WithHeader("Cache-Control", "public, max-age=300")
}

// OpenAPI is the OpenAPI 3.1 spec of /api/v1 (public).
func OpenAPI(r *web.Request) *web.Response {
	hub, _ := json.Marshal(services.From(r).HubURL(r.Request))
	var compact bytes.Buffer
	if err := json.Compact(&compact, resources.OpenAPI); err != nil {
		return web.Fail(err)
	}
	res := web.JSON(nil)
	res.Body = bytes.ReplaceAll(compact.Bytes(), []byte("__HUB__"), hub[1:len(hub)-1])

	return res.WithHeader("Cache-Control", "public, max-age=300").WithHeader("Access-Control-Allow-Origin", "*")
}

// Emblem is a player's drawn emblem as SVG, at /emblems/<id>.svg?v=<version>:
// the avatar URL apps get, so they show emblems with a plain <img>.
func Emblem(r *web.Request) *web.Response {
	id := strings.TrimSuffix(r.PathValue("id"), ".svg")
	svg, version, err := emblem.PlayerSVG(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if svg == "" {
		return web.Fail(&apierr.Error{Status: http.StatusNotFound, Message: "Emblem not found", Header: http.Header{"Cache-Control": {"no-store"}}})
	}
	etag := `"` + version + `"`
	cache := "public, max-age=60"
	if r.URL.Query().Get("v") == version {
		cache = "public, max-age=31536000, immutable"
	}
	res := web.Text(svg).
		WithHeader("Content-Type", "image/svg+xml; charset=utf-8").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'none'; sandbox").
		WithHeader("Cross-Origin-Resource-Policy", "cross-origin").
		WithHeader("Access-Control-Allow-Origin", "*").
		WithHeader("ETag", etag).
		WithHeader("Cache-Control", cache)
	if r.Header.Get("If-None-Match") == etag {
		res.Status = http.StatusNotModified
		res.Body = nil
	}

	return res
}

// Health answers /healthz before any other middleware (so the container's
// own check isn't refused by the trusted-host check): 200 when the database
// answers, 503 otherwise.
type Health struct{}

func (Health) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path != "/healthz" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return next(r)
	}
	if _, err := db.SelectOne[int](r, `select 1`); err != nil {
		res := web.JSON(map[string]any{"ok": false, "error": "database unreachable"})
		res.Body = []byte(`{"ok":false,"error":"database unreachable"}`)

		return res.WithStatus(http.StatusServiceUnavailable)
	}
	res := web.JSON(nil)
	res.Body = []byte(`{"ok":true}`)

	return res
}
