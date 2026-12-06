package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/accounts"
	"app/economy"
	"app/support/random"
	"app/tests"
)

// fakeDiscord answers the token exchange and the profile request; the code
// picks the profile.
type fakeDiscord struct {
	mu       sync.Mutex
	profiles map[string]map[string]any
	forms    []url.Values
}

func (d *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch r.URL.Path {
	case "/token":
		_ = r.ParseForm()
		d.forms = append(d.forms, r.PostForm)
		code := r.PostForm.Get("code")
		if d.profiles[code] == nil {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)

			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-" + code, "refresh_token": "rt-" + code, "expires_in": 604800, "scope": "identify email", "token_type": "Bearer"})
	case "/users/@me":
		code := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer at-")
		profile := d.profiles[code]
		if profile == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}
		_ = json.NewEncoder(w).Encode(profile)
	default:
		http.NotFound(w, r)
	}
}

func (d *fakeDiscord) add(code string, profile map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.profiles[code] = profile
}

// discordHub boots the hub with Discord configured and Discord itself faked.
func discordHub(t *testing.T) (*laraveltest.Client, *fakeDiscord) {
	t.Helper()
	fake := &fakeDiscord{profiles: map[string]map[string]any{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	oldToken, oldUser := accounts.DiscordTokenURL, accounts.DiscordUserURL
	accounts.DiscordTokenURL, accounts.DiscordUserURL = srv.URL+"/token", srv.URL+"/users/@me"
	t.Cleanup(func() { accounts.DiscordTokenURL, accounts.DiscordUserURL = oldToken, oldUser })
	client := tests.New(t, tests.Env(map[string]string{
		"BETTER_AUTH_DISCORD_CLIENT_ID":     "1485911823516434562",
		"BETTER_AUTH_DISCORD_CLIENT_SECRET": "discord-secret",
	}))

	return client.WithHeader("Origin", tests.HubURL).WithoutRedirects(), fake
}

// startLogin posts the client's login start and returns Discord's authorize URL.
func startLogin(t *testing.T, client *laraveltest.Client, callbackURL string) *url.URL {
	t.Helper()
	res := client.PostJSON(tests.HubURL+"/api/auth/sign-in/social", map[string]any{"provider": "discord", "callbackURL": callbackURL}).AssertOK()
	body := res.JSON[struct {
		URL      string `json:"url"`
		Redirect bool   `json:"redirect"`
	}]()
	if !body.Redirect {
		t.Fatalf("redirect flag missing: %s", res.Body)
	}
	u, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}

	return u
}

func callback(client *laraveltest.Client, state, code string) *http.Response {
	res := client.Get(tests.HubURL + "/api/auth/callback/discord?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code))

	return &http.Response{StatusCode: res.Status, Header: res.Header}
}

func sessionUser(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	res := client.GetJSON(tests.HubURL + "/api/auth/get-session").AssertOK()
	var body *struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body == nil {
		return ""
	}

	return body.User.ID
}

func profile(id, email string, verified bool) map[string]any {
	avatar := "abc123"

	return map[string]any{"id": id, "username": "player" + id, "global_name": "Player " + id, "discriminator": "0", "email": email, "verified": verified, "avatar": avatar}
}

func discordID() string {
	return "9" + strings.Map(func(r rune) rune {
		return '0' + r%10
	}, random.Alphanumeric(17))
}

func TestDiscordAuthorizeURLMatchesBetterAuth(t *testing.T) {
	client, _ := discordHub(t)
	u := startLogin(t, client, "/games")
	if u.Scheme != "https" || u.Host != "discord.com" || u.Path != "/api/oauth2/authorize" {
		t.Fatalf("authorize endpoint %s", u)
	}
	q := u.Query()
	if q.Get("client_id") != "1485911823516434562" || q.Get("redirect_uri") != tests.HubURL+"/api/auth/callback/discord" ||
		q.Get("scope") != "identify email" || q.Get("response_type") != "code" || q.Get("prompt") != "none" {
		t.Fatalf("authorize params %v", q)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{32}$`).MatchString(q.Get("state")) {
		t.Fatalf("state %q", q.Get("state"))
	}
	if q.Has("code_challenge") || q.Has("code_challenge_method") {
		t.Fatal("better-auth's Discord login sent no PKCE challenge")
	}
	order := regexp.MustCompile(`^response_type=code&client_id=1485911823516434562&state=[A-Za-z0-9]{32}&scope=identify\+email&redirect_uri=http%3A%2F%2Fhub\.test%2Fapi%2Fauth%2Fcallback%2Fdiscord&prompt=none$`)
	if !order.MatchString(u.RawQuery) {
		t.Fatalf("query %s", u.RawQuery)
	}
}

func TestDiscordLoginCreatesANewPlayer(t *testing.T) {
	client, fake := discordHub(t)
	ctx := client.Context()
	id := discordID()
	email := "New-" + id + "@Discord.Test"
	fake.add("code-new", profile(id, email, true))
	state := startLogin(t, client, "/games").Query().Get("state")

	res := callback(client, state, "code-new")
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/games" {
		t.Fatalf("callback: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if !strings.Contains(strings.Join(res.Header.Values("Set-Cookie"), "\n"), "better-auth.session_token=") {
		t.Fatalf("no session cookie: %v", res.Header.Values("Set-Cookie"))
	}
	form := fake.forms[len(fake.forms)-1]
	if form.Get("grant_type") != "authorization_code" || form.Get("redirect_uri") != tests.HubURL+"/api/auth/callback/discord" ||
		form.Get("client_id") != "1485911823516434562" || form.Get("client_secret") != "discord-secret" || form.Get("code") != "code-new" {
		t.Fatalf("token exchange form %v", form)
	}

	type row struct {
		UserID      string  `db:"user_id"`
		Email       string  `db:"email"`
		Name        string  `db:"name"`
		Image       *string `db:"image"`
		Verified    bool    `db:"email_verified"`
		Gems        int     `db:"gems"`
		AccessToken *string `db:"access_token"`
		Scope       *string `db:"scope"`
	}
	got, err := db.SelectOne[row](ctx, `select a.user_id, u.email, u.name, u.image, u.email_verified, u.gems, a.access_token, a.scope
		from account a join "user" u on u.id = a.user_id where a.provider_id = 'discord' and a.account_id = ?`, id)
	tests.NoErr(t, err)
	tests.Equal(t, got.Email, strings.ToLower(email))
	tests.Equal(t, got.Name, "Player "+id)
	tests.Equal(t, got.Verified, true)
	tests.Equal(t, got.Gems, economy.StarterGems, "welcome gems")
	tests.Equal(t, *got.Image, "https://cdn.discordapp.com/avatars/"+id+"/abc123.png")
	tests.Equal(t, *got.AccessToken, "at-code-new")
	tests.Equal(t, *got.Scope, "identify,email")
	tests.Equal(t, sessionUser(t, client), got.UserID)
}

func TestDiscordLoginSignsInTheLinkedPlayerAndRefreshesTokens(t *testing.T) {
	client, fake := discordHub(t)
	ctx := client.Context()
	user := tests.CreateUser(t, ctx, "Linked", "linked-"+random.Alphanumeric(8)+"@test.local")
	id := discordID()
	_, err := db.Exec(ctx, `insert into account (id, account_id, provider_id, user_id, access_token) values (?, ?, 'discord', ?, 'old-token')`, random.Alphanumeric(32), id, user.ID)
	tests.NoErr(t, err)
	// The Discord email changed since: the account link decides, not the email.
	fake.add("code-linked", profile(id, "elsewhere-"+id+"@discord.test", true))
	state := startLogin(t, client, "/").Query().Get("state")

	res := callback(client, state, "code-linked")
	tests.Equal(t, res.StatusCode, http.StatusFound)
	tests.Equal(t, res.Header.Get("Location"), "/")
	tests.Equal(t, sessionUser(t, client), user.ID)
	token, err := db.SelectOne[string](ctx, `select access_token from account where provider_id = 'discord' and account_id = ?`, id)
	tests.NoErr(t, err)
	tests.Equal(t, token, "at-code-linked")
	players, err := db.SelectOne[int](ctx, `select count(*)::int from "user" where email = ?`, "elsewhere-"+id+"@discord.test")
	tests.NoErr(t, err)
	tests.Equal(t, players, 0, "players made for the new email")
}

func TestDiscordLoginLinksAVerifiedEmailOnlyWhenBothSidesVerifiedIt(t *testing.T) {
	client, fake := discordHub(t)
	ctx := client.Context()

	verified := tests.CreateUser(t, ctx, "Verified", "verified-"+strings.ToLower(random.Alphanumeric(8))+"@test.local")
	_, err := db.Exec(ctx, `update "user" set email_verified = true where id = ?`, verified.ID)
	tests.NoErr(t, err)
	id := discordID()
	fake.add("code-link", profile(id, strings.ToUpper(verified.Email), true))
	state := startLogin(t, client, "/games").Query().Get("state")
	res := callback(client, state, "code-link")
	tests.Equal(t, res.Header.Get("Location"), "/games")
	owner, err := db.SelectOne[string](ctx, `select user_id from account where provider_id = 'discord' and account_id = ?`, id)
	tests.NoErr(t, err)
	tests.Equal(t, owner, verified.ID)
	tests.Equal(t, sessionUser(t, client), verified.ID)

	// Another browser: a stored email nobody verified is never linked.
	other := client.NewBrowser().WithHeader("Origin", tests.HubURL).WithoutRedirects()
	unverified := tests.CreateUser(t, ctx, "Unverified", "unverified-"+strings.ToLower(random.Alphanumeric(8))+"@test.local")
	id2 := discordID()
	fake.add("code-unverified", profile(id2, unverified.Email, true))
	state = startLogin(t, other, "/games").Query().Get("state")
	res = callback(other, state, "code-unverified")
	tests.Equal(t, res.StatusCode, http.StatusFound)
	tests.Equal(t, res.Header.Get("Location"), "/login?error=account_not_linked")
	linked, err := db.SelectOne[int](ctx, `select count(*)::int from account where provider_id = 'discord' and account_id = ?`, id2)
	tests.NoErr(t, err)
	tests.Equal(t, linked, 0)
	tests.Equal(t, sessionUser(t, other), "")
}

func TestDiscordCallbackRefusesAStateItDidNotIssue(t *testing.T) {
	client, fake := discordHub(t)
	fake.add("code-state", profile(discordID(), "state@discord.test", true))
	startLogin(t, client, "/games")
	res := callback(client, "not-the-state-not-the-state-1234", "code-state")
	tests.Equal(t, res.StatusCode, http.StatusFound)
	tests.Equal(t, res.Header.Get("Location"), "/login?error=state_mismatch")
	tests.Equal(t, len(fake.forms), 0, "token exchanges")
	tests.Equal(t, sessionUser(t, client), "")
}
