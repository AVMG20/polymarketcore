// Package hub is the session API the hub UI reads (contract §3): games, the
// leaderboard, profiles, the feed, search, the launch of a game (flow A) and
// /connect (flow B).
package hub

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/access"
	"app/appurls"
	"app/models"
	"app/readmodel"
	"app/registry"
	"app/requests"
	"app/services"
	"app/support/apierr"
)

// Config is the public settings the login pages need.
func Config(r *web.Request) *web.Response {
	return web.JSON(struct {
		Discord bool `json:"discord"`
	}{services.From(r).Discord != nil})
}

// Showcase lists the public verified games for the signed-out landing page.
func Showcase(r *web.Request) *web.Response {
	games, err := readmodel.Showcase(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Games []readmodel.ShowcaseGame `json:"games"`
	}{games})
}

// GamesResponse is GET /api/games: the games and the viewer's own order (null when never set).
type GamesResponse struct {
	Games []readmodel.GameSummary `json:"games"`
	Order []string                `json:"order"`
}

// LoadGames builds GamesResponse for the signed-in viewer.
func LoadGames(r *web.Request) (GamesResponse, error) {
	viewer := access.Viewer(r)
	games, err := readmodel.Games(r, viewer, readmodel.GameFilter{})
	if err != nil {
		return GamesResponse{}, err
	}
	order, err := db.SelectOne[models.TextArray](r, `select game_order from "user" where id = ?`, viewer.ID)
	if err != nil && !db.IsNotFound(err) {
		return GamesResponse{}, err
	}

	return GamesResponse{Games: games, Order: order}, nil
}

// Games is GET /api/games.
func Games(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	res, err := LoadGames(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(res)
}

// Game is GET /api/games/:slug.
func Game(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	detail, err := readmodel.Game(r, r.PathValue("slug"), access.Viewer(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}

// Leaderboard is GET /api/leaderboard?limit&offset.
func Leaderboard(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	page, err := requests.ParseLeaderboard(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	board, err := readmodel.Ranking(r, u.ID, page.Limit, page.Offset)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(board)
}

// Player is GET /api/players/:id.
func Player(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	profile, err := readmodel.PlayerProfile(r, r.PathValue("id"), access.Viewer(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(profile)
}

// Feed is GET /api/feed?before=<iso>: the 50 events before it.
func Feed(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	raw, err := requests.ParseFeedBefore(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	filter := readmodel.FeedFilter{}
	if raw != "" {
		before, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return web.Fail(apierr.BadRequest("before: Invalid ISO datetime"))
		}
		filter.Before = &before
	}
	events, err := readmodel.Feed(r, filter)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Events []readmodel.FeedEvent `json:"events"`
	}{events})
}

// Search is GET /api/search?q=: players whose name matches.
func Search(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	q, err := requests.ParseSearch(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	players, err := readmodel.SearchPlayers(r, q, 8)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Players []readmodel.SearchPlayer `json:"players"`
	}{players})
}

// Launch is flow A: the iframe URL for a game with a fresh launch token in
// the hash, and a /connect path to open it in its own tab. Drafts and games
// of unverified apps launch only for the app owner and admins.
func Launch(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	type row struct {
		models.Game
		AppBaseURL  string  `db:"app_base_url"`
		AppVerified bool    `db:"app_verified"`
		AppOwner    *string `db:"app_owner"`
	}
	game, err := db.SelectOne[row](r, `select `+models.GameColumns+`, a.base_url as app_base_url, a.verified as app_verified, a.owner_user_id as app_owner
		from games g join apps a on a.id = g.app_id where g.slug = ? and g.retired_at is null and a.status = 'active'`, r.PathValue("slug"))
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	allowed := err == nil && ((game.Visibility == "public" && game.AppVerified) || (game.AppOwner != nil && *game.AppOwner == u.ID) || access.IsAdmin(r, u))
	if !allowed {
		return web.Fail(apierr.NotFound("Game not found"))
	}
	s := services.From(r)
	token, err := s.Keys.For(r, u.ID, game.AppID, s.HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}
	gameURL := game.AppBaseURL + game.PlayPath

	return web.JSON(struct {
		URL       string `json:"url"`
		DirectURL string `json:"directUrl"`
		App       struct {
			ID     string `json:"id"`
			Origin string `json:"origin"`
		} `json:"app"`
		Game struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"game"`
	}{
		URL:       gameURL + "#pnx=" + token,
		DirectURL: "/connect?app=" + encodeURIComponent(game.AppID) + "&return=" + encodeURIComponent(gameURL),
		App: struct {
			ID     string `json:"id"`
			Origin string `json:"origin"`
		}{game.AppID, registry.Origin(game.AppBaseURL)},
		Game: struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		}{game.Slug, game.Name},
	}).WithHeader("Cache-Control", "no-store")
}

// encodeURIComponent escapes as JavaScript's encodeURIComponent does.
func encodeURIComponent(s string) string {
	return strings.NewReplacer("+", "%20", "%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*", "%7E", "~").Replace(url.QueryEscape(s))
}

// Connect is flow B: /connect?app=<appId>&return=<absolute url>. The return
// URL is checked before the login bounce, so the hub never sends a player
// through its login page towards a URL it would refuse anyway.
func Connect(r *web.Request) *web.Response {
	query := r.URL.Query()
	appID := query.Get("app")
	if appID == "" {
		return web.Fail(apierr.BadRequest("Missing app"))
	}
	app, err := registry.ActiveApp(r, appID)
	if err != nil {
		return web.Fail(err)
	}
	returnURL := appurls.ReturnURL(query.Get("return"), app.ReturnURLPrefixes)
	if returnURL == "" {
		return web.Fail(apierr.BadRequest("Return URL is not registered for this app"))
	}
	u := models.CurrentUser(r)
	if u == nil {
		back := "/connect?app=" + encodeURIComponent(app.ID) + "&return=" + encodeURIComponent(returnURL)

		return sendRedirect("/login?redirect=" + encodeURIComponent(back))
	}
	s := services.From(r)
	token, err := s.Keys.For(r, u.ID, app.ID, s.HubURL(nil))
	if err != nil {
		return web.Fail(err)
	}

	return sendRedirect(returnURL+"#pnx="+token).WithHeader("Cache-Control", "no-store")
}

// sendRedirect is h3's sendRedirect: a 302 with a meta-refresh page as its body.
func sendRedirect(location string) *web.Response {
	page := `<!DOCTYPE html><html><head><meta http-equiv="refresh" content="0; url=` + strings.ReplaceAll(location, `"`, "%22") + `"></head></html>`

	return web.HTML(page).WithStatus(http.StatusFound).WithHeader("Content-Type", "text/html").WithHeader("Location", location)
}
