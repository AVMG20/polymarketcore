// Package pages renders the hub's Inertia pages. Each page gets the data its
// first paint needs as the preload prop, keyed like the client's resource
// cache (useResource), so pages show their content at once, as the Nuxt
// hub's server-rendered pages did, and refresh from the session API.
package pages

import (
	"fmt"
	"slices"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/access"
	"app/economy"
	"app/emblem"
	"app/feedback"
	"app/handlers/hub"
	"app/handlers/myapps"
	"app/handlers/public"
	"app/models"
	"app/readmodel"
	"app/registry"
	"app/services"
)

type preload map[string]any

func render(r *web.Request, component, title string, data preload, params ...string) *web.Response {
	if title != "" {
		head.Merge(r, head.Head{Title: title})
	}
	if data == nil {
		data = preload{}
	}
	props := inertia.Props{"preload": data}
	for i := 0; i+1 < len(params); i += 2 {
		props[params[i]] = params[i+1]
	}

	return inertia.Render(component, props)
}

// Home is the dashboard for players and the landing page for visitors.
func Home(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		games, err := readmodel.Showcase(r)
		if err != nil {
			return web.Fail(err)
		}

		return render(r, "Index", "Polynux", preload{"pnx-showcase": map[string]any{"games": games}})
	}
	data := preload{}
	feed, err := readmodel.Feed(r, readmodel.FeedFilter{})
	if err != nil {
		return web.Fail(err)
	}
	data["pnx-feed"] = map[string]any{"events": feed}
	games, err := hub.LoadGames(r)
	if err != nil {
		return web.Fail(err)
	}
	data["pnx-games"] = games

	return render(r, "Index", "Polynux", data)
}

func config(r *web.Request) map[string]any {
	return map[string]any{"discord": services.From(r).Discord != nil}
}

// Login is the sign-in page.
func Login(r *web.Request) *web.Response {
	return render(r, "Login", "Sign in · Polynux", preload{"pnx-config": config(r)})
}

// Register is the sign-up page.
func Register(r *web.Request) *web.Response {
	return render(r, "Register", "Create account · Polynux", preload{"pnx-config": config(r)})
}

// ResetPassword opens a one-time reset link an admin created.
func ResetPassword(r *web.Request) *web.Response {
	return render(r, "ResetPassword", "New password · Polynux", nil)
}

// Feed is the activity feed.
func Feed(r *web.Request) *web.Response {
	events, err := readmodel.Feed(r, readmodel.FeedFilter{})
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Feed", "Feed · Polynux", preload{"pnx-feed-stream": map[string]any{"events": events}})
}

// Games is the games list.
func Games(r *web.Request) *web.Response {
	games, err := hub.LoadGames(r)
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Games/Index", "Games · Polynux", preload{"pnx-games": games})
}

// Game is a game's page; an unknown game shows its "not found" state.
func Game(r *web.Request) *web.Response {
	slug := r.PathValue("slug")
	detail, err := readmodel.Game(r, slug, access.Viewer(r))
	if err != nil {
		return render(r, "Games/Show", "Game · Polynux", nil, "slug", slug)
	}

	threads, err := feedback.Threads(r, access.Viewer(r), slug, true, "")
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Games/Show", detail.Game.Name+" · Polynux", preload{"pnx-game-" + slug: detail, "pnx-feedback-" + slug + "-open": threads}, "slug", slug)
}

// Feedback is the list of a game's feedback threads (?status=closed for the closed ones).
func Feedback(r *web.Request) *web.Response {
	slug, status := r.PathValue("slug"), "open"
	if r.URL.Query().Get("status") == "closed" {
		status = "closed"
	}
	threads, err := feedback.Threads(r, access.Viewer(r), slug, status == "open", "")
	if err != nil {
		return render(r, "Games/Feedback/Index", "Feedback · Polynux", nil, "slug", slug)
	}

	return render(r, "Games/Feedback/Index", threads.Game.Name+" feedback · Polynux", preload{"pnx-feedback-" + slug + "-" + status: threads}, "slug", slug)
}

// FeedbackThread is one feedback thread and its replies.
func FeedbackThread(r *web.Request) *web.Response {
	slug, id := r.PathValue("slug"), r.PathValue("id")
	thread, err := feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return render(r, "Games/Feedback/Show", "Feedback · Polynux", nil, "slug", slug, "id", id)
	}

	return render(r, "Games/Feedback/Show", thread.Title+" · Polynux", preload{"pnx-feedback-thread-" + id: thread}, "slug", slug, "id", id)
}

// MyFeedback is every thread the player opened, with how it ended.
func MyFeedback(r *web.Request) *web.Response {
	page, err := feedback.Search(r, access.Viewer(r), feedback.Filter{Author: models.CurrentUser(r).ID})
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Feedback", "My feedback · Polynux", preload{"pnx-my-feedback": page})
}

// Play is the full-screen game page (the launch token is fetched by the page, never cached).
func Play(r *web.Request) *web.Response {
	games, err := hub.LoadGames(r)
	if err != nil {
		return web.Fail(err)
	}
	title := "Loading · Polynux"
	slug := r.PathValue("slug")
	if i := slices.IndexFunc(games.Games, func(g readmodel.GameSummary) bool { return g.Slug == slug }); i >= 0 {
		title = games.Games[i].Name + " · Polynux"
	}

	return render(r, "Play", title, preload{"pnx-games": games}, "slug", slug)
}

// Player is a player's profile.
func Player(r *web.Request) *web.Response {
	id := r.PathValue("id")
	profile, err := readmodel.PlayerProfile(r, id, access.Viewer(r))
	if err != nil {
		return render(r, "Players/Show", "Player · Polynux", nil, "id", id)
	}

	return render(r, "Players/Show", profile.Player.Name+" · Polynux", preload{"pnx-player-" + id: profile}, "id", id)
}

// Leaderboard ranks every player.
func Leaderboard(r *web.Request) *web.Response {
	board, err := readmodel.Ranking(r, models.CurrentUser(r).ID, 25, 0)
	if err != nil {
		return web.Fail(err)
	}
	games, err := hub.LoadGames(r)
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Leaderboard", "Leaderboard · Polynux", preload{"pnx-leaderboard-25-0": board, "pnx-games": games})
}

// Gems is the gem history: stats of the range and the first page of the ledger.
func Gems(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	rng := r.URL.Query().Get("range")
	if !slices.Contains(readmodel.GemRanges, rng) {
		rng = "30d"
	}
	today := economy.Day(time.Now())
	stats, err := readmodel.Stats(r, u.ID, rng, today)
	if err != nil {
		return web.Fail(err)
	}
	ledger, err := readmodel.History(r, u.ID, readmodel.HistoryFilter{Range: rng, PageSize: 25, Today: today})
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Gems", "Gem history · Polynux", preload{
		"pnx-gem-stats-" + rng: stats,
		fmt.Sprintf(`pnx-gem-ledger-{"range":"%s","pageSize":25}`, rng): ledger,
	})
}

// Developers is the "make a game" page with the agent brief.
func Developers(r *web.Request) *web.Response {
	guide, err := public.Guide(services.From(r).HubURL(r.Request))
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Developers", "Make a game · Polynux", preload{"pnx-dev-guide": guide})
}

// Settings is the profile and account page.
func Settings(r *web.Request) *web.Response {
	return render(r, "Settings/Index", "Settings · Polynux", preload{"pnx-config": config(r)})
}

// Emblem is the emblem editor.
func Emblem(r *web.Request) *web.Response {
	entries, err := emblem.History(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Settings/Emblem", "Emblem · Polynux", preload{"pnx-emblem-history": map[string]any{"entries": entries}})
}

// Developer is the player's games, their apps and developer tokens.
func Developer(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	apps, err := registry.ListAppsWithGames(r, u.ID, services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}
	tokens, err := registry.ListTokens(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Settings/Developer/Index", "My games · Polynux", preload{
		"pnx-my-apps":    map[string]any{"apps": apps},
		"pnx-dev-tokens": map[string]any{"tokens": tokens, "max": economy.MaxDeveloperTokens},
	})
}

// DeveloperApp is an app the player may manage and its games.
func DeveloperApp(r *web.Request) *web.Response {
	id := r.PathValue("id")
	detail, err := myapps.Load(r, models.CurrentUser(r), id)
	if err != nil {
		return render(r, "Settings/Developer/App", "App · Polynux", nil, "id", id)
	}

	return render(r, "Settings/Developer/App", detail.App.Name+" · Polynux", preload{"pnx-my-app-" + id: detail}, "id", id)
}

// DeveloperGame is the editor of one of an app's games.
func DeveloperGame(r *web.Request) *web.Response {
	id, slug := r.PathValue("id"), r.PathValue("slug")
	detail, err := myapps.Load(r, models.CurrentUser(r), id)
	if err != nil {
		return render(r, "Settings/Developer/Game", "Game · Polynux", nil, "id", id, "slug", slug)
	}
	title := "Game · Polynux"
	if i := slices.IndexFunc(detail.Games, func(g registry.OwnedGame) bool { return g.Slug == slug }); i >= 0 {
		title = "Edit " + detail.Games[i].Name + " · Polynux"
	}

	return render(r, "Settings/Developer/Game", title, preload{"pnx-my-app-" + id: detail}, "id", id, "slug", slug)
}

// AdminApps is the review queue and the app registry.
func AdminApps(r *web.Request) *web.Response {
	apps, err := registry.ListAppsWithGames(r, "", services.From(r).HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Admin/Apps", "Apps · Polynux", preload{"pnx-admin-apps": map[string]any{"apps": apps}})
}

// AdminPlayers is the admin player list.
func AdminPlayers(r *web.Request) *web.Response {
	players, err := readmodel.PlayersForAdmin(r, "", 50, 0, services.From(r).IsAdminEmail)
	if err != nil {
		return web.Fail(err)
	}

	return render(r, "Admin/Players", "Players · Polynux", preload{"pnx-admin-players": players})
}
