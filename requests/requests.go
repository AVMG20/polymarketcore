// Package requests reads the bodies and query strings the hub accepts. Each
// parser checks fields in the order the Nuxt hub's zod schemas declared them
// and returns the same first message, so apps and coding agents keep reading
// the same statusMessage (testdata/validation.json holds zod's answers).
package requests

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"app/appurls"
	"app/economy"
	"app/feedback"
	"app/readmodel"
	"app/registry"
	"app/support/check"
)

// Query turns a query string into what h3's getQuery gave zod: a string per
// key, or a list for a repeated key.
func Query(values url.Values) any {
	out := map[string]any{}
	for key, list := range values {
		if len(list) == 1 {
			out[key] = list[0]

			continue
		}
		items := make([]any, len(list))
		for i, v := range list {
			items[i] = v
		}
		out[key] = items
	}

	return out
}

// Spend is the POST /api/v1/gems/spend body.
type Spend struct {
	PlayerID       string
	Amount         int
	Game           string
	Reason         *string
	IdempotencyKey string
}

func ParseSpend(body any) (Spend, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return Spend{}, err
	}
	var s Spend
	if s.PlayerID, err = o.Field("playerId").String("", check.MinLen(1), check.MaxLen(100)); err != nil {
		return s, err
	}
	amount, err := o.Field("amount").Number("", check.Int(), check.Min(1), check.Max(100_000))
	if err != nil {
		return s, err
	}
	s.Amount = int(amount)
	if s.Game, err = o.Field("game").String("", check.MinLen(1), check.MaxLen(40)); err != nil {
		return s, err
	}
	if s.Reason, err = o.Field("reason").NullishString("", check.MaxLen(200)); err != nil {
		return s, err
	}
	if s.IdempotencyKey, err = o.Field("idempotencyKey").String("", check.MinLen(8), check.MaxLen(100)); err != nil {
		return s, err
	}

	return s, nil
}

// ParseRefund reads the POST /api/v1/gems/refund body.
func ParseRefund(body any) (string, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return "", err
	}

	return o.Field("spendId").String("", check.MinLen(1), check.MaxLen(100))
}

// Stars is the PUT /api/v1/stars body.
type Stars struct {
	PlayerID string
	Game     string
	Stars    int
	Seq      int64
}

func ParseStars(body any) (Stars, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return Stars{}, err
	}
	var s Stars
	if s.PlayerID, err = o.Field("playerId").String("playerId is required (the launch token sub)", check.MinLen(1), check.MaxLen(100)); err != nil {
		return s, err
	}
	if s.Game, err = o.Field("game").String("game is required (a slug from your manifest)", check.MinLen(1), check.MaxLen(40)); err != nil {
		return s, err
	}
	stars, err := o.Field("stars").Number("stars is required: an integer level from 0 to 10",
		check.Int().Msg("stars must be an integer"), check.Min(0).Msg("stars must be 0 or more"), check.Max(10).Msg("stars must be 10 or less"))
	if err != nil {
		return s, err
	}
	s.Stars = int(stars)
	seq, err := o.Field("seq").Number("seq is required: a positive integer you increase with every change for this player and game",
		check.Int().Msg("seq must be an integer"), check.Positive().Msg("seq must be a positive integer"),
		check.Max(check.MaxSafeInteger).Msg("seq must be at most 2^53 - 1 (a ms timestamp or a ledger row id fits)"))
	if err != nil {
		return s, err
	}
	s.Seq = int64(seq)

	return s, nil
}

// ParseStarsQuery reads ?game= of GET /api/v1/stars/:playerId ("" when absent).
func ParseStarsQuery(query any) (string, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return "", err
	}
	game, err := o.Field("game").OptionalString("", check.MinLen(1), check.MaxLen(40))
	if err != nil || game == nil {
		return "", err
	}

	return *game, nil
}

// ParseTestLaunch reads the optional { game } of POST .../test-launch.
func ParseTestLaunch(body any) (string, error) {
	v := check.Root(body)
	if m, ok := body.(map[string]any); ok && len(m) == 0 {
		return "", nil
	}
	o, err := v.Object("")
	if err != nil {
		return "", err
	}
	game, err := o.Field("game").OptionalString("")
	if err != nil || game == nil {
		return "", err
	}

	return *game, nil
}

// ParseTokenName reads the { name } of POST /api/developer/tokens.
func ParseTokenName(body any) (string, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return "", err
	}

	return o.Field("name").String("name is required", check.Trim(), check.MinLen(1).Msg("name must not be empty"), check.MaxLen(60).Msg("name must be at most 60 characters"))
}

// GameOrderMax is the most slugs a saved game order holds.
const GameOrderMax = 200

// ParseGameOrder reads the { order } of PUT /api/me/game-order.
func ParseGameOrder(body any) ([]string, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return nil, err
	}
	arr, err := o.Field("order").Array("order must be an array of game slugs")
	if err != nil {
		return nil, err
	}
	order, err := arr.Strings("", check.Matches(registry.SlugPattern).Msg("order: each entry must be a game slug"))
	if err != nil {
		return nil, err
	}

	return order, arr.Check("", check.MaxItems(GameOrderMax).Msg(fmt.Sprintf("order may hold at most %d games", GameOrderMax)))
}

func nameRules() []check.Rule[string] {
	return []check.Rule[string]{check.Trim(), check.MinLen(1).Msg("name must not be empty"), check.MaxLen(60).Msg("name must be at most 60 characters")}
}

// urlList is returnUrlPrefixes: 1-20 strings, or absent.
func urlList(v check.Value) ([]string, error) {
	if v.Undefined() {
		return nil, nil
	}
	arr, err := v.Array("")
	if err != nil {
		return nil, err
	}
	list, err := arr.Strings("")
	if err != nil {
		return nil, err
	}
	if err := arr.Check("", check.MinItems(1).Msg("returnUrlPrefixes must list at least one URL (or be omitted)"),
		check.MaxItems(20).Msg("returnUrlPrefixes may list at most 20 URLs")); err != nil {
		return nil, err
	}
	if list == nil {
		list = []string{}
	}

	return list, nil
}

// repoURL is the repoUrl field: an https URL, or null (or "") to clear it.
// The outer pointer is nil when the field is absent.
func repoURL(v check.Value) (**string, error) {
	if v.Undefined() {
		return nil, nil
	}
	var cleared *string
	if v.IsNull() {
		return &cleared, nil
	}
	s, ok := v.V.(string)
	if !ok {
		return nil, check.Fail(v.Path, "repoUrl must be an https URL or null")
	}
	if strings.TrimSpace(s) == "" {
		return &cleared, nil
	}
	url, problem := appurls.RepoURL(s, "repoUrl")
	if problem != "" {
		return nil, check.Fail(v.Path, problem)
	}
	set := &url

	return &set, nil
}

// RegisterApp is the body that registers an app.
type RegisterApp struct {
	ID                string
	Name              string
	BaseURL           string
	ReturnURLPrefixes []string
	RepoURL           **string
}

func ParseRegisterApp(body any) (RegisterApp, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return RegisterApp{}, err
	}
	var a RegisterApp
	if a.ID, err = o.Field("id").String("id is required", check.Matches(registry.SlugPattern).Msg("id must match [a-z0-9-]{2,40} (lowercase letters, digits and dashes)")); err != nil {
		return a, err
	}
	if a.Name, err = o.Field("name").String("name is required", nameRules()...); err != nil {
		return a, err
	}
	if a.BaseURL, err = o.Field("baseUrl").String("baseUrl is required"); err != nil {
		return a, err
	}
	if a.ReturnURLPrefixes, err = urlList(o.Field("returnUrlPrefixes")); err != nil {
		return a, err
	}
	if a.RepoURL, err = repoURL(o.Field("repoUrl")); err != nil {
		return a, err
	}

	return a, nil
}

// UpdateApp is the optional fields of an app edit.
type UpdateApp struct {
	Name              *string
	BaseURL           *string
	ReturnURLPrefixes []string
	RepoURL           **string
	Status            string
}

// Empty reports whether nothing is set.
func (u UpdateApp) Empty() bool {
	return u.Name == nil && u.BaseURL == nil && u.ReturnURLPrefixes == nil && u.RepoURL == nil && u.Status == ""
}

func parseUpdateApp(o check.Object) (UpdateApp, error) {
	var u UpdateApp
	var err error
	if u.Name, err = o.Field("name").OptionalString("", nameRules()...); err != nil {
		return u, err
	}
	if u.BaseURL, err = o.Field("baseUrl").OptionalString(""); err != nil {
		return u, err
	}
	if u.ReturnURLPrefixes, err = urlList(o.Field("returnUrlPrefixes")); err != nil {
		return u, err
	}
	if u.RepoURL, err = repoURL(o.Field("repoUrl")); err != nil {
		return u, err
	}

	return u, nil
}

// ParseUpdateApp reads the developer API's PATCH /apps/:id body.
func ParseUpdateApp(body any) (UpdateApp, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return UpdateApp{}, err
	}

	return parseUpdateApp(o)
}

// ParseAdminUpdateApp also takes status (admin PATCH /api/admin/apps/:id).
func ParseAdminUpdateApp(body any) (UpdateApp, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return UpdateApp{}, err
	}
	u, err := parseUpdateApp(o)
	if err != nil {
		return u, err
	}
	u.Status, err = o.Field("status").OptionalEnum("", "active", "disabled")

	return u, err
}

// ParseOwnAppUpdate is the owner's PATCH /api/me/apps/:id: details and/or status.
func ParseOwnAppUpdate(body any) (UpdateApp, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return UpdateApp{}, err
	}
	u, err := parseUpdateApp(o)
	if err != nil {
		return u, err
	}
	if u.Status, err = o.Field("status").OptionalEnum("status must be 'active' or 'disabled'", "active", "disabled"); err != nil {
		return u, err
	}
	if u.Empty() {
		return u, check.Fail("", "Send at least one of name, baseUrl, returnUrlPrefixes, repoUrl or status")
	}

	return u, nil
}

// PasswordReset is the admin's { email } or { playerId }.
type PasswordReset struct {
	Email    string
	PlayerID string
}

func ParsePasswordReset(body any) (PasswordReset, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return PasswordReset{}, check.Fail("", "Invalid input")
	}
	email, emailErr := o.Field("email").String("", check.Email().Msg("email must be an email address"))
	if emailErr == nil {
		return PasswordReset{Email: email}, nil
	}
	id, idErr := o.Field("playerId").String("", check.MinLen(1), check.MaxLen(100))
	if idErr == nil {
		return PasswordReset{PlayerID: id}, nil
	}
	// zod's union: when only one option failed past its types, report that one.
	emailTyped := !o.Field("email").Undefined() && o.Field("email").Kind() == "string"
	idTyped := !o.Field("playerId").Undefined() && o.Field("playerId").Kind() == "string"
	switch {
	case emailTyped && !idTyped:
		return PasswordReset{}, emailErr
	case idTyped && !emailTyped:
		return PasswordReset{}, idErr
	}

	return PasswordReset{}, check.Fail("", "Invalid input")
}

// Page is a limit and offset from a query string.
type Page struct {
	Limit  int
	Offset int
}

// AdminPlayers is ?q&limit&offset of GET /api/admin/players.
type AdminPlayers struct {
	Q string
	Page
}

func ParseAdminPlayers(query any) (AdminPlayers, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return AdminPlayers{}, err
	}
	var a AdminPlayers
	q, err := o.Field("q").OptionalString("", check.MaxLen(100))
	if err != nil {
		return a, err
	}
	if q != nil {
		a.Q = *q
	}
	a.Page, err = parsePage(o, 50, 100)

	return a, err
}

func parsePage(o check.Object, defLimit, maxLimit float64) (Page, error) {
	limit, err := o.Field("limit").CoercedNumber(defLimit, check.Int(), check.Min(1), check.Max(maxLimit))
	if err != nil {
		return Page{}, err
	}
	offset, err := o.Field("offset").CoercedNumber(0, check.Int(), check.Min(0), check.Max(1_000_000))
	if err != nil {
		return Page{}, err
	}

	return Page{Limit: int(limit), Offset: int(offset)}, nil
}

// ParseLeaderboard is ?limit&offset of GET /api/leaderboard.
func ParseLeaderboard(query any) (Page, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return Page{}, err
	}

	return parsePage(o, 100, 200)
}

// ParseHistory is the query of GET /api/gems/history.
func ParseHistory(query any) (readmodel.HistoryFilter, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return readmodel.HistoryFilter{}, err
	}
	var f readmodel.HistoryFilter
	page, err := o.Field("page").CoercedNumber(1, check.Int(), check.Min(1), check.Max(10_000))
	if err != nil {
		return f, err
	}
	size, err := o.Field("pageSize").CoercedNumber(25, check.Int(), check.Min(1), check.Max(100))
	if err != nil {
		return f, err
	}
	f.Page, f.PageSize = int(page), int(size)
	if f.Range, err = o.Field("range").OptionalEnum("", readmodel.GemRanges...); err != nil {
		return f, err
	}
	if f.Dir, err = o.Field("dir").OptionalEnum("", "in", "out"); err != nil {
		return f, err
	}
	if f.Kind, err = o.Field("kind").OptionalEnum("", readmodel.GemHistoryKinds...); err != nil {
		return f, err
	}
	game, err := o.Field("game").OptionalString("", check.Matches(registry.SlugPattern).Msg("game must be a game slug"))
	if err != nil {
		return f, err
	}
	if game != nil {
		f.Game = *game
	}
	before, err := o.Field("before").OptionalString("", check.MinLen(1), check.MaxLen(64))
	if err != nil {
		return f, err
	}
	if before != nil {
		f.Before = *before
	}

	return f, nil
}

// ParseStatsRange is ?range of GET /api/gems/stats (default 30d).
func ParseStatsRange(query any) (string, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return "", err
	}
	if o.Field("range").Undefined() {
		return "30d", nil
	}

	return o.Field("range").Enum("", readmodel.GemRanges...)
}

// ParseFeedBefore is ?before of GET /api/feed: an ISO datetime with offset.
func ParseFeedBefore(query any) (string, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return "", err
	}
	before, err := o.Field("before").OptionalString("", check.ISODateTime())
	if err != nil || before == nil {
		return "", err
	}

	return *before, nil
}

// ParseSearch is ?q of GET /api/search.
func ParseSearch(query any) (string, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return "", err
	}
	q, err := o.Field("q").OptionalString("", check.MaxLen(60))
	if err != nil || q == nil {
		return "", err
	}

	return *q, nil
}

// ParseSetAdmin is { admin } of PUT /api/admin/players/:id/admin.
func ParseSetAdmin(body any) (bool, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return false, err
	}

	return o.Field("admin").Bool("")
}

// ParseVerify is the optional { publish } of POST /api/admin/apps/:id/verify.
func ParseVerify(body any) (bool, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return false, nil
	}
	field := o.Field("publish")
	if field.Undefined() {
		return false, nil
	}

	return field.Bool("")
}

// Manifest checks and reads the PUT /api/v1/manifest body.
func ParseManifest(body any) (registry.Manifest, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return registry.Manifest{}, err
	}
	var m registry.Manifest
	if m.RepoURL, err = repoURL(o.Field("repoUrl")); err != nil {
		return m, err
	}
	games, err := o.Field("games").Array("games must be an array")
	if err != nil {
		return m, err
	}
	for i := range games.Items {
		game, err := parseManifestGame(games.Item(i))
		if err != nil {
			return m, err
		}
		m.Games = append(m.Games, game)
	}
	if err := games.Check("", check.MaxItems(100).Msg("a manifest lists at most 100 games")); err != nil {
		return m, err
	}
	seen := map[string]bool{}
	for _, g := range m.Games {
		if seen[g.Slug] {
			return m, check.Fail("games", fmt.Sprintf("duplicate slug %s: list each game once", g.Slug))
		}
		seen[g.Slug] = true
	}

	return m, nil
}

var (
	starKeyPattern  = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	accentPattern   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	playPathPattern = regexp.MustCompile(`^[^#\s\\]*$`)
)

func optionalText(v check.Value, field string, max int) (*string, error) {
	return v.NullishString("", check.MaxLen(max).Msg(fmt.Sprintf("%s must be at most %d characters", field, max)))
}

func playPathRules() []check.Rule[string] {
	return []check.Rule[string]{
		check.MaxLen(500).Msg("playPath must be at most 500 characters"),
		check.StartsWith("/").Msg("playPath must start with / (it is appended to the app baseUrl)"),
		check.Matches(playPathPattern).Msg("playPath must not contain #, spaces or backslashes"),
	}
}

// imageField checks an icon or cover: an image URL, or for icons inline SVG or lucide:<name>.
func imageField(v check.Value, field string) (*string, error) {
	if v.Undefined() || v.IsNull() {
		return nil, nil
	}
	s, err := v.String("")
	if err != nil {
		return nil, err
	}
	if field == "icon" && registry.IsInlineSVG(s) {
		if problem := registry.InlineSVGProblem(s); problem != "" {
			return nil, check.Fail(v.Path, problem)
		}

		return &s, nil
	}
	if field == "icon" && strings.HasPrefix(s, "lucide:") {
		if !slices.Contains(registry.GameIconNames, s[7:]) {
			names := make([]string, len(registry.GameIconNames))
			for i, n := range registry.GameIconNames {
				names[i] = "lucide:" + n
			}

			return nil, check.Fail(v.Path, fmt.Sprintf("icon %s is not available; use one of %s, an image URL or inline SVG", s, strings.Join(names, ", ")))
		}

		return &s, nil
	}
	if _, problem := appurls.ImageURL(s, field); problem != "" {
		if field == "icon" {
			problem += " (or a lucide icon name like lucide:dices, or inline SVG)"
		}

		return nil, check.Fail(v.Path, problem)
	}

	return &s, nil
}

// videoField checks a trailer: a YouTube link or an .mp4 or .webm URL.
func videoField(v check.Value) (*string, error) {
	if v.Undefined() || v.IsNull() {
		return nil, nil
	}
	s, err := v.String("")
	if err != nil {
		return nil, err
	}
	href, problem := appurls.VideoURL(s, "video")
	if problem != "" {
		return nil, check.Fail(v.Path, problem)
	}

	return &href, nil
}

func parseManifestGame(v check.Value) (registry.ManifestGame, error) {
	o, err := v.Object("")
	if err != nil {
		return registry.ManifestGame{}, err
	}
	var g registry.ManifestGame
	reserved := check.Test(fmt.Sprintf("slug is reserved by the hub (%s): choose another", strings.Join(registry.ReservedSlugs, ", ")),
		func(s string) bool { return !slices.Contains(registry.ReservedSlugs, s) })
	if g.Slug, err = o.Field("slug").String("slug is required", check.Matches(registry.SlugPattern).Msg("slug must match [a-z0-9-]{2,40}"), reserved); err != nil {
		return g, err
	}
	if g.Name, err = o.Field("name").String("name is required", nameRules()...); err != nil {
		return g, err
	}
	if g.Tagline, err = optionalText(o.Field("tagline"), "tagline", 120); err != nil {
		return g, err
	}
	if g.Description, err = optionalText(o.Field("description"), "description", 10_000); err != nil {
		return g, err
	}
	g.PlayPath = "/"
	if field := o.Field("playPath"); !field.Undefined() {
		if g.PlayPath, err = field.String("", playPathRules()...); err != nil {
			return g, err
		}
	}
	if g.Icon, err = imageField(o.Field("icon"), "icon"); err != nil {
		return g, err
	}
	if g.Cover, err = imageField(o.Field("cover"), "cover"); err != nil {
		return g, err
	}
	if g.Video, err = videoField(o.Field("video")); err != nil {
		return g, err
	}
	if g.Accent, err = o.Field("accent").NullishString("", check.Matches(accentPattern).Msg("accent must be a hex colour like #e0a100")); err != nil {
		return g, err
	}
	if g.Visibility, err = o.Field("visibility").OptionalEnum("visibility must be 'draft' or 'public'", "draft", "public"); err != nil {
		return g, err
	}
	if field := o.Field("stars"); !field.Undefined() {
		arr, err := field.Array("")
		if err != nil {
			return g, err
		}
		for i := range arr.Items {
			star, err := parseManifestStar(arr.Item(i))
			if err != nil {
				return g, err
			}
			g.Stars = append(g.Stars, star)
		}
		if err := arr.Check("", check.MaxItems(economy.MaxStarsPerGame).Msg(fmt.Sprintf("a game declares at most %d stars (levels 1-10)", economy.MaxStarsPerGame))); err != nil {
			return g, err
		}
	}
	keys := map[string]bool{}
	for _, s := range g.Stars {
		if keys[s.Key] {
			return g, check.Fail(o.Path+".stars", fmt.Sprintf("duplicate star key %s: every star key must be unique within the game", s.Key))
		}
		keys[s.Key] = true
	}

	return g, nil
}

func parseManifestStar(v check.Value) (registry.ManifestStar, error) {
	o, err := v.Object("")
	if err != nil {
		return registry.ManifestStar{}, err
	}
	var s registry.ManifestStar
	if s.Key, err = o.Field("key").String("key is required", check.Matches(starKeyPattern).Msg("key must match [a-z0-9-]{1,40}")); err != nil {
		return s, err
	}
	if s.Name, err = o.Field("name").String("name is required", nameRules()...); err != nil {
		return s, err
	}
	if s.Description, err = optionalText(o.Field("description"), "description", 300); err != nil {
		return s, err
	}

	return s, nil
}

// OwnedGame is the owner's partial edit of one of their games; nil leaves a
// field alone, a set field holding nil clears it.
type OwnedGame struct {
	Name        *string
	Tagline     **string
	Description **string
	PlayPath    *string
	Icon        **string
	Cover       **string
	Video       **string
	Accent      **string
	Visibility  string
}

func emptyToNull(v check.Value) check.Value {
	if s, ok := v.V.(string); ok && strings.TrimSpace(s) == "" {
		return check.Value{Path: v.Path, V: nil, Set: true}
	}

	return v
}

func ParseOwnedGame(body any) (OwnedGame, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return OwnedGame{}, err
	}
	var g OwnedGame
	if g.Name, err = o.Field("name").OptionalString("", nameRules()...); err != nil {
		return g, err
	}
	trimmedOrNil := func(field string, max int, trim bool) (**string, error) {
		v := o.Field(field)
		if v.Undefined() {
			return nil, nil
		}
		var out *string
		if v.IsNull() {
			return &out, nil
		}
		s, err := v.String("", check.MaxLen(max).Msg(fmt.Sprintf("%s must be at most %d characters", field, max)))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(s) != "" {
			if trim {
				s = strings.TrimSpace(s)
			}
			out = &s
		}

		return &out, nil
	}
	if g.Tagline, err = trimmedOrNil("tagline", 120, true); err != nil {
		return g, err
	}
	if g.Description, err = trimmedOrNil("description", 10_000, false); err != nil {
		return g, err
	}
	if g.PlayPath, err = o.Field("playPath").OptionalString("", playPathRules()...); err != nil {
		return g, err
	}
	image := func(field string) (**string, error) {
		v := o.Field(field)
		if v.Undefined() {
			return nil, nil
		}
		s, err := imageField(emptyToNull(v), field)
		if err != nil {
			return nil, err
		}

		return &s, nil
	}
	if g.Icon, err = image("icon"); err != nil {
		return g, err
	}
	if g.Cover, err = image("cover"); err != nil {
		return g, err
	}
	if v := o.Field("video"); !v.Undefined() {
		video, err := videoField(emptyToNull(v))
		if err != nil {
			return g, err
		}
		g.Video = &video
	}
	if v := o.Field("accent"); !v.Undefined() {
		accent, err := emptyToNull(v).NullishString("", check.Matches(accentPattern).Msg("accent must be a hex colour like #e0a100"))
		if err != nil {
			return g, err
		}
		g.Accent = &accent
	}
	if g.Visibility, err = o.Field("visibility").OptionalEnum("visibility must be 'draft' or 'public'", "draft", "public"); err != nil {
		return g, err
	}
	if g.Name == nil && g.Tagline == nil && g.Description == nil && g.PlayPath == nil && g.Icon == nil && g.Cover == nil && g.Video == nil && g.Accent == nil && g.Visibility == "" {
		return g, check.Fail("", "Send at least one field to update")
	}

	return g, nil
}

func feedbackText(field string, max int) []check.Rule[string] {
	return []check.Rule[string]{
		check.Trim(),
		check.MaxLen(max).Msg(fmt.Sprintf("%s must be at most %d characters", field, max)),
		check.Test(field+" must not contain null characters", func(s string) bool { return !strings.ContainsRune(s, 0) }),
	}
}

// ParseNewFeedback reads the POST /api/games/:slug/feedback body; the text is optional.
func ParseNewFeedback(body any) (feedback.NewThread, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return feedback.NewThread{}, err
	}
	var t feedback.NewThread
	if t.Kind, err = o.Field("kind").Enum("kind must be 'bug', 'idea' or 'other'", feedback.Kinds...); err != nil {
		return t, err
	}
	if t.Title, err = o.Field("title").String("title is required", append(feedbackText("title", 120), check.MinLen(1).Msg("title must not be empty"))...); err != nil {
		return t, err
	}
	text, err := o.Field("body").NullishString("", feedbackText("body", 5_000)...)
	if text != nil {
		t.Body = *text
	}

	return t, err
}

// ParseFeedbackReply reads the POST …/feedback/:id/replies body.
func ParseFeedbackReply(body any) (string, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return "", err
	}

	return o.Field("body").String("body is required", append(feedbackText("body", 5_000), check.MinLen(1).Msg("body must not be empty"))...)
}

// ParseFeedbackChange reads the PATCH …/feedback/:id body: { open: true } or { open: false, outcome?, note? }.
func ParseFeedbackChange(body any) (feedback.Change, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return feedback.Change{}, err
	}
	var c feedback.Change
	if c.Open, err = o.Field("open").Bool("open must be true or false"); err != nil {
		return c, err
	}
	if c.Outcome, err = o.Field("outcome").OptionalEnum("outcome must be 'resolved' or 'declined'", feedback.Outcomes...); err != nil {
		return c, err
	}
	note, err := o.Field("note").NullishString("", feedbackText("note", 1_000)...)
	if err != nil {
		return c, err
	}
	if note != nil {
		c.Note = *note
	}
	if c.Open && (c.Outcome != "" || c.Note != "") {
		return c, check.Fail("", "outcome and note go with closing (open: false)")
	}

	return c, nil
}

// FeedbackPage is which threads a list asks for.
type FeedbackPage struct {
	Open   bool
	Before string
}

// ParseFeedbackPage reads ?status=open|closed&before=<id>.
func ParseFeedbackPage(query any) (FeedbackPage, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return FeedbackPage{}, err
	}
	status, err := o.Field("status").OptionalEnum("status must be 'open' or 'closed'", "open", "closed")
	if err != nil {
		return FeedbackPage{}, err
	}
	page := FeedbackPage{Open: status != "closed"}
	before, err := o.Field("before").OptionalString("", check.MaxLen(100))
	if before != nil {
		page.Before = *before
	}

	return page, err
}

// ParseBefore reads ?before=<id>, "" when absent.
func ParseBefore(query any) (string, error) {
	o, err := check.Root(query).Object("")
	if err != nil {
		return "", err
	}
	before, err := o.Field("before").OptionalString("", check.MaxLen(100))
	if err != nil || before == nil {
		return "", err
	}

	return *before, nil
}

// ReadNotifications is which notifications to mark read; one of the two is set.
type ReadNotifications struct {
	Through  string
	Feedback string
}

// ParseReadNotifications reads the POST /api/me/notifications/read body.
func ParseReadNotifications(body any) (ReadNotifications, error) {
	o, err := check.Root(body).Object("")
	if err != nil {
		return ReadNotifications{}, err
	}
	through, err := o.Field("through").OptionalString("", check.MaxLen(100))
	if err != nil {
		return ReadNotifications{}, err
	}
	thread, err := o.Field("feedback").OptionalString("", check.MaxLen(100))
	if err != nil {
		return ReadNotifications{}, err
	}
	switch {
	case through != nil && *through != "" && thread == nil:
		return ReadNotifications{Through: *through}, nil
	case thread != nil && *thread != "" && through == nil:
		return ReadNotifications{Feedback: *thread}, nil
	}

	return ReadNotifications{}, check.Fail("", "Send either through (a notification id) or feedback (a thread id)")
}
