package feature_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/accounts"
	"app/economy"
	"app/support/random"
	"app/tests"
)

func testEmail() string { return "auth-" + strings.ToLower(random.Alphanumeric(9)) + "@test.local" }

func TestSignUpFitsLongOrControlCharacterNames(t *testing.T) {
	tests.Equal(t, accounts.FitName("  Bob  "), "Bob")
	tests.Equal(t, accounts.FitName("Al‮ice\u0007"), "Alice")
	tests.Equal(t, utf8.RuneCountInString(accounts.FitName(strings.Repeat("★", 40))), accounts.NameMaxLength)
}

func TestSignUpPaysTheWelcomeGrantOnceAndIgnoresRoleAndGems(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	ctx := client.Context()
	res := client.PostJSON("/api/auth/sign-up/email", map[string]any{
		"email": testEmail(), "password": "password123", "name": strings.Repeat("x", 40),
		"gems": 1_000_000, "role": "admin", "welcomeGranted": true,
	}).AssertOK()
	id := res.JSON[struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}]().User.ID
	type row struct {
		Gems           int
		Role           string
		WelcomeGranted bool
		Name           string
	}
	got, err := db.SelectOne[row](ctx, `select gems, role, welcome_granted, name from "user" where id = ?`, id)
	tests.NoErr(t, err)
	tests.Equal(t, got, row{Gems: economy.StarterGems, Role: "player", WelcomeGranted: true, Name: strings.Repeat("x", accounts.NameMaxLength)})
	tests.Equal(t, tests.LedgerSum(t, ctx, id), economy.StarterGems)
}

func TestSignUpRefusesAnAvatarThatIsNotAnHTTPSImageURL(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	client.PostJSON("/api/auth/sign-up/email", map[string]any{"email": testEmail(), "password": "password123", "name": "Eve", "image": "javascript:alert(1)"}).
		AssertStatus(http.StatusBadRequest)
}

// sessionSetCookie is the raw session cookie value a response set.
func sessionSetCookie(t *testing.T, header http.Header) string {
	t.Helper()
	for _, line := range header.Values("Set-Cookie") {
		if value, ok := strings.CutPrefix(line, tests.SessionCookie+"="); ok {
			value, _, _ = strings.Cut(value, ";")

			return value
		}
	}
	t.Fatal("no session cookie set")

	return ""
}

func TestSignUpAndSignInSetTheBetterAuthSessionCookie(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	ctx := client.Context()
	email := testEmail()
	up := client.PostJSON("/api/auth/sign-up/email", map[string]any{"email": email, "password": "password123", "name": "Ann"}).AssertOK()
	raw := sessionSetCookie(t, up.Header)
	// better-call's format: encodeURIComponent(token + "." + base64(HMAC-SHA256(secret, token))).
	signed, err := url.QueryUnescape(raw)
	tests.NoErr(t, err)
	token, _, _ := strings.Cut(signed, ".")
	tests.Equal(t, signed, tests.SignCookie(token))
	tests.Equal(t, raw, url.QueryEscape(signed))
	userID := up.JSON[struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}]().User.ID
	owner, err := db.SelectOne[string](ctx, `select user_id from session where token = ?`, token)
	tests.NoErr(t, err)
	tests.Equal(t, owner, userID)
	client.GetJSON("/api/auth/get-session").AssertOK().AssertJSONPath("user.email", email)

	browser := browserOf(client)
	browser.GetJSON("/api/auth/get-session").AssertOK().AssertExactJSON(nil)
	browser.PostJSON("/api/auth/sign-in/email", map[string]any{"email": email, "password": "wrong-password"}).AssertStatus(http.StatusUnauthorized)
	in := browser.PostJSON("/api/auth/sign-in/email", map[string]any{"email": strings.ToUpper(email), "password": "password123"}).AssertOK()
	sessionSetCookie(t, in.Header)
	browser.GetJSON("/api/auth/get-session").AssertOK().AssertJSONPath("user.id", userID)
	browser.PostJSON("/api/auth/sign-out", map[string]any{}).AssertOK()
	browser.GetJSON("/api/auth/get-session").AssertOK().AssertExactJSON(nil)
}

func TestABetterAuthSessionCookieIsAccepted(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	ctx := client.Context()
	// A session row and cookie as better-auth wrote them (the signature
	// nearly always holds "+", "/" or "=", which the browser sends encoded).
	for range 5 {
		player := tests.CreatePlayer(t, ctx, 0)
		token := tests.StartSession(t, ctx, player)
		browserOf(client).WithCookie(tests.SessionCookie, tests.SignCookie(token)).
			GetJSON("/api/auth/get-session").AssertOK().AssertJSONPath("user.id", player)
		browserOf(client).WithCookie(tests.SessionCookie, tests.SignCookie(token)+"x").
			GetJSON("/api/auth/get-session").AssertOK().AssertExactJSON(nil)
	}
}

func TestAnAdminResetLinkSetsThePasswordAndSignsOutEverywhere(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	ctx := client.Context()
	email := testEmail()
	player := browserOf(client)
	player.PostJSON("/api/auth/sign-up/email", map[string]any{"email": email, "password": "password123", "name": "Ann"}).AssertOK()
	other := browserOf(client)
	other.PostJSON("/api/auth/sign-in/email", map[string]any{"email": email, "password": "password123"}).AssertOK()
	id, err := db.SelectOne[string](ctx, `select id from "user" where email = ?`, email)
	tests.NoErr(t, err)
	tests.Equal(t, sessionsOf(t, ctx, id), 2)

	admin, _ := adminClient(t, client)
	link := admin.PostJSON("/api/admin/password-reset", map[string]any{"email": email}).AssertOK().
		AssertJSONPath("expiresInMinutes", 60).JSON[struct {
		URL string `json:"url"`
	}]().URL
	if !strings.HasPrefix(link, tests.HubURL+"/reset-password?token=") {
		t.Fatalf("unexpected link %s", link)
	}
	u, err := url.Parse(link)
	tests.NoErr(t, err)
	token := u.Query().Get("token")
	tests.Equal(t, len(token), 24)

	browserOf(client).PostJSON("/api/auth/reset-password", map[string]any{"token": token, "newPassword": "short"}).AssertStatus(http.StatusBadRequest)
	browserOf(client).PostJSON("/api/auth/reset-password", map[string]any{"token": token, "newPassword": "new-password-1"}).AssertOK().AssertJSON(map[string]any{"status": true})
	browserOf(client).PostJSON("/api/auth/reset-password", map[string]any{"token": token, "newPassword": "new-password-2"}).AssertStatus(http.StatusBadRequest)

	tests.Equal(t, sessionsOf(t, ctx, id), 0)
	player.GetJSON("/api/auth/get-session").AssertOK().AssertExactJSON(nil)
	other.GetJSON("/api/auth/get-session").AssertOK().AssertExactJSON(nil)
	browserOf(client).PostJSON("/api/auth/sign-in/email", map[string]any{"email": email, "password": "password123"}).AssertStatus(http.StatusUnauthorized)
	browserOf(client).PostJSON("/api/auth/sign-in/email", map[string]any{"email": email, "password": "new-password-1"}).AssertOK()
}

func sessionsOf(t *testing.T, ctx context.Context, userID string) int {
	t.Helper()
	n, err := db.SelectOne[int](ctx, `select count(*)::int from session where user_id = ?`, userID)
	tests.NoErr(t, err)

	return n
}

// browserOf is a fresh browser on the hub's pages (better-auth's origin check wants an Origin).
func browserOf(client *laraveltest.Client) *laraveltest.Client {
	return client.NewBrowser().WithHeader("Origin", tests.HubURL)
}
