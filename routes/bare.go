package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/appapi"
	"app/handlers/devapi"
	"app/handlers/mcp"
	"app/handlers/public"
)

// Bare holds the cookieless routes: the app API (contract §2), the developer
// API (§2a), the MCP server and the public documents. They run no session, CSRF or Inertia.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/.well-known/jwks.json", public.JWKS)
	route.Get("/developers.md", public.DevelopersMD)
	route.Get("/llms.txt", public.LLMs)
	route.Get("/developers/hello-game/{file}", public.HelloGame)
	route.Get("/emblems/{id}", public.Emblem)
	route.Get("/api/v1/openapi.json", public.OpenAPI)

	dev := route.Prefix("/api/v1/developer").Middleware(devapi.Auth{})
	dev.Get("/apps", devapi.Index)
	dev.Post("/apps", devapi.Store)
	dev.Get("/apps/{id}", devapi.Show)
	dev.Patch("/apps/{id}", devapi.Update)
	dev.Delete("/apps/{id}", devapi.Destroy)
	dev.Post("/apps/{id}/rotate-key", devapi.RotateKey)
	dev.Get("/apps/{id}/games", devapi.Games)
	dev.Post("/apps/{id}/test-launch", devapi.TestLaunch)
	dev.Fallback(notFound)

	route.Middleware(devapi.Auth{}).Handle("/mcp", mcp.Server())

	app := route.Prefix("/api/v1").Middleware(appapi.Auth{})
	app.Get("/ping", appapi.Ping)
	app.Put("/manifest", appapi.Manifest)
	app.Get("/players/{playerId}", appapi.Player)
	app.Post("/gems/spend", appapi.Spend)
	app.Post("/gems/refund", appapi.Refund)
	app.Put("/stars", appapi.SetStars)
	app.Get("/stars/{playerId}", appapi.Stars)
	app.Fallback(notFound)
}
