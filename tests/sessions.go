package tests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/support/random"
)

// AuthSecret is BETTER_AUTH_SECRET in tests.
const AuthSecret = "test-secret-test-secret-test-secret"

// SessionCookie is the better-auth session cookie's name on the (http) test hub.
const SessionCookie = "better-auth.session_token"

// SignCookie is a better-auth (better-call) signed cookie value for a session
// token: token "." base64(HMAC-SHA256(secret, token)), before URL encoding.
func SignCookie(token string) string {
	mac := hmac.New(sha256.New, []byte(AuthSecret))
	mac.Write([]byte(token))

	return token + "." + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// StartSession inserts a session row for the player, as better-auth wrote
// them, and returns its token.
func StartSession(t testing.TB, ctx context.Context, userID string) string {
	t.Helper()
	token := random.Alphanumeric(32)
	_, err := db.Exec(ctx, `insert into session (id, expires_at, token, user_id) values (?, ?, ?, ?)`,
		random.Alphanumeric(32), time.Now().Add(7*24*time.Hour), token, userID)
	NoErr(t, err)

	return token
}

// ActingAs returns a client signed in as the player through a real session cookie.
func ActingAs(t testing.TB, c *laraveltest.Client, userID string) *laraveltest.Client {
	t.Helper()

	return c.WithCookie(SessionCookie, SignCookie(StartSession(t, c.Context(), userID)))
}
