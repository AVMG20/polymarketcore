package feature_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"app/tests"
)

// keysOf is the keys of a JSON object in the order the body sent them.
func keysOf(t *testing.T, raw string) []string {
	t.Helper()
	dec := json.NewDecoder(stringReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("not a JSON object: %s", raw)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		tests.NoErr(t, err)
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		tests.NoErr(t, dec.Decode(&skip))
	}

	return keys
}

func wantKeys(t *testing.T, raw string, want ...string) {
	t.Helper()
	if got := keysOf(t, raw); !slices.Equal(got, want) {
		t.Fatalf("keys %v, want %v (%s)", got, want, raw)
	}
}

var userKeys = []string{"name", "email", "emailVerified", "image", "createdAt", "updatedAt", "gems", "role", "claimedThrough", "id"}

func TestAuthEndpointsAnswerInBetterAuthsShapes(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	email := testEmail()

	up := client.PostJSON("/api/auth/sign-up/email", map[string]any{"name": "Shape", "email": email, "password": "shape-pass-1"}).AssertOK()
	wantKeys(t, up.Body, "token", "user")
	user := up.JSON[struct {
		User json.RawMessage `json:"user"`
	}]().User
	wantKeys(t, string(user), userKeys...)

	in := client.PostJSON("/api/auth/sign-in/email", map[string]any{"email": email, "password": "shape-pass-1"}).AssertOK()
	wantKeys(t, in.Body, "redirect", "token", "user")

	session := client.Get("/api/auth/get-session").AssertOK()
	wantKeys(t, session.Body, "session", "user")
	got := session.JSON[struct {
		Session json.RawMessage `json:"session"`
	}]().Session
	wantKeys(t, string(got), "expiresAt", "token", "createdAt", "updatedAt", "ipAddress", "userAgent", "userId", "id")

	listed := client.Get("/api/auth/list-accounts").AssertOK().JSON[[]json.RawMessage]()
	tests.Equal(t, len(listed), 1)
	wantKeys(t, string(listed[0]), "accountId", "providerId", "userId", "createdAt", "updatedAt", "id", "scopes")

	changed := client.PostJSON("/api/auth/change-password", map[string]any{"currentPassword": "shape-pass-1", "newPassword": "shape-pass-2", "revokeOtherSessions": true}).AssertOK()
	wantKeys(t, changed.Body, "token", "user")
	if changed.JSON[struct {
		Token *string `json:"token"`
	}]().Token == nil {
		t.Fatal("revoking other sessions must start a new session and return its token")
	}
	client.Get("/api/auth/get-session").AssertOK()
}

func TestAuthFailuresAnswerWithBetterAuthsMessageAndCode(t *testing.T) {
	client := tests.New(t).WithHeader("Origin", tests.HubURL)
	cases := []struct {
		path   string
		body   map[string]any
		status int
		want   string
	}{
		{"/api/auth/sign-in/email", map[string]any{"email": "nobody@test.local", "password": "whatever-1"}, http.StatusUnauthorized, `{"message":"Invalid email or password","code":"INVALID_EMAIL_OR_PASSWORD"}`},
		{"/api/auth/sign-in/email", map[string]any{"email": "bad", "password": "x"}, http.StatusBadRequest, `{"message":"Invalid email","code":"INVALID_EMAIL"}`},
		{"/api/auth/sign-in/email", map[string]any{}, http.StatusBadRequest, `{"message":"[body.email] Invalid input: expected string, received undefined; [body.password] Invalid input: expected string, received undefined","code":"VALIDATION_ERROR"}`},
		{"/api/auth/sign-up/email", map[string]any{"name": "x", "email": "bad", "password": "shape-pass-1"}, http.StatusBadRequest, `{"message":"[body.email] Invalid email address","code":"VALIDATION_ERROR"}`},
		{"/api/auth/sign-up/email", map[string]any{"name": "", "email": testEmail(), "password": "shape-pass-1"}, http.StatusBadRequest, `{"message":"Name is required"}`},
		{"/api/auth/sign-up/email", map[string]any{"name": "Pw", "email": testEmail(), "password": "short"}, http.StatusBadRequest, `{"message":"Password too short","code":"PASSWORD_TOO_SHORT"}`},
		{"/api/auth/reset-password", map[string]any{}, http.StatusBadRequest, `{"message":"[body.newPassword] Invalid input: expected string, received undefined","code":"VALIDATION_ERROR"}`},
		{"/api/auth/reset-password", map[string]any{"token": "nope", "newPassword": "abcdefgh1"}, http.StatusBadRequest, `{"message":"Invalid token","code":"INVALID_TOKEN"}`},
		{"/api/auth/update-user", map[string]any{"name": "x"}, http.StatusUnauthorized, `{"message":"Unauthorized","code":"UNAUTHORIZED"}`},
		{"/api/auth/sign-in/social", map[string]any{}, http.StatusBadRequest, `{"message":"[body.provider] Invalid input","code":"VALIDATION_ERROR"}`},
		{"/api/auth/sign-in/social", map[string]any{"provider": "github"}, http.StatusNotFound, `{"message":"Provider not found","code":"PROVIDER_NOT_FOUND"}`},
	}
	for _, c := range cases {
		res := client.PostJSON(c.path, c.body).AssertStatus(c.status)
		tests.Equal(t, res.Body, c.want, c.path)
	}
}

func stringReader(s string) *strings.Reader { return strings.NewReader(s) }
