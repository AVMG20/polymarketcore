package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers/admin"
	"app/handlers/feedbackmetoos"
	"app/handlers/feedbackreplies"
	"app/handlers/gamefeedback"
	"app/handlers/hub"
	"app/handlers/live"
	"app/handlers/me"
	"app/handlers/myapps"
	"app/handlers/pages"
	"app/handlers/sessions"
	"app/support/apierr"
)

// Web holds the pages and the cookie-authenticated session API.
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", pages.Home)
	route.Get("/developers", pages.Developers)
	route.Get("/reset-password", pages.ResetPassword)
	route.Middleware(access.Guests{}).Group(func(route *routing.Router) {
		route.Get("/login", pages.Login).Name("login")
		route.Get("/register", pages.Register)
	})
	route.Middleware(access.Players{}).Group(func(route *routing.Router) {
		route.Get("/games", pages.Games)
		route.Get("/games/{slug}", pages.Game)
		route.Get("/games/{slug}/feedback", pages.Feedback)
		route.Get("/games/{slug}/feedback/{id}", pages.FeedbackThread)
		route.Get("/play/{slug}", pages.Play)
		route.Get("/players/{id}", pages.Player)
		route.Get("/leaderboard", pages.Leaderboard)
		route.Get("/feed", pages.Feed)
		route.Get("/feedback", pages.MyFeedback)
		route.Get("/gems", pages.Gems)
		route.Get("/settings", pages.Settings)
		route.Get("/settings/emblem", pages.Emblem)
		route.Get("/settings/developer", pages.Developer)
		route.Get("/settings/developer/apps/{id}", pages.DeveloperApp)
		route.Get("/settings/developer/apps/{id}/games/{slug}", pages.DeveloperGame)
	})
	route.Middleware(access.Admins{}).Group(func(route *routing.Router) {
		route.Get("/admin/apps", pages.AdminApps)
		route.Get("/admin/players", pages.AdminPlayers)
	})

	// Flow B (contract §1).
	route.Get("/connect", hub.Connect)

	// Sign-up and login, where better-auth answered. The Discord callback is
	// registered at Discord and must not change.
	auth := route.Prefix("/api/auth")
	auth.Post("/sign-up/email", sessions.SignUp)
	auth.Post("/sign-in/email", sessions.SignIn)
	auth.Post("/sign-out", sessions.SignOut)
	auth.Get("/get-session", sessions.GetSession)
	auth.Post("/change-password", sessions.ChangePassword)
	auth.Post("/reset-password", sessions.ResetPassword)
	auth.Post("/update-user", sessions.UpdateUser)
	auth.Get("/list-accounts", sessions.Accounts)
	auth.Post("/sign-in/social", sessions.SignInSocial)
	auth.Post("/link-social", sessions.LinkSocial)
	auth.Get("/sign-in/discord", sessions.Discord)
	auth.Get("/callback/discord", sessions.DiscordCallback)

	api := route.Prefix("/api")
	api.Get("/config", hub.Config)
	api.Get("/showcase", hub.Showcase)
	api.Get("/me", me.Show)
	api.Put("/me/emblem", me.SaveEmblem)
	api.Get("/me/emblem/history", me.EmblemHistory)
	api.Put("/me/game-order", me.SaveGameOrder)
	api.Get("/me/feedback", me.Feedback)
	api.Get("/me/notifications", me.Notifications)
	api.Post("/me/notifications/read", me.ReadNotifications)
	api.Post("/gems/claim", me.Claim)
	api.Get("/gems/history", me.History)
	api.Get("/gems/stats", me.Stats)
	api.Get("/games", hub.Games)
	api.Get("/games/{slug}", hub.Game)
	api.Get("/games/{slug}/feedback", gamefeedback.Index)
	api.Post("/games/{slug}/feedback", gamefeedback.Store)
	api.Get("/games/{slug}/feedback/{id}", gamefeedback.Show)
	api.Patch("/games/{slug}/feedback/{id}", gamefeedback.Update)
	api.Delete("/games/{slug}/feedback/{id}", gamefeedback.Destroy)
	api.Put("/games/{slug}/feedback/{id}/me-too", feedbackmetoos.Update)
	api.Delete("/games/{slug}/feedback/{id}/me-too", feedbackmetoos.Destroy)
	api.Post("/games/{slug}/feedback/{id}/replies", feedbackreplies.Store)
	api.Delete("/games/{slug}/feedback/{id}/replies/{reply}", feedbackreplies.Destroy)
	api.Get("/leaderboard", hub.Leaderboard)
	api.Get("/players/{id}", hub.Player)
	api.Get("/feed", hub.Feed)
	api.Get("/search", hub.Search)
	api.Get("/play/{slug}/launch", hub.Launch)
	api.Handle("/presence", live.Presence()).Timeout(0)

	api.Get("/developer/tokens", me.Tokens)
	api.Post("/developer/tokens", me.CreateToken)
	api.Delete("/developer/tokens/{id}", me.RevokeToken)

	api.Get("/me/apps", myapps.Index)
	api.Post("/me/apps", myapps.Store)
	api.Get("/me/apps/{id}", myapps.Show)
	api.Patch("/me/apps/{id}", myapps.Update)
	api.Post("/me/apps/{id}/rotate-key", myapps.RotateKey)
	api.Patch("/me/apps/{id}/games/{slug}", myapps.UpdateGame)

	api.Get("/admin/apps", admin.Apps)
	api.Post("/admin/apps", admin.StoreApp)
	api.Patch("/admin/apps/{id}", admin.UpdateApp)
	api.Post("/admin/apps/{id}/rotate-key", admin.RotateKey)
	api.Post("/admin/apps/{id}/verify", admin.Verify)
	api.Post("/admin/password-reset", admin.ResetLink)
	api.Get("/admin/players", admin.Players)
	api.Put("/admin/players/{id}/admin", admin.SetAdmin)

	route.Fallback(notFound)
}

// notFound is the 404 for a path no route matches, with the h3 message.
func notFound(r *web.Request) *web.Response {
	return web.Fail(&apierr.Error{Status: http.StatusNotFound, Message: "Page not found: " + r.URL.Path, Data: map[string]string{"path": r.URL.Path}})
}
