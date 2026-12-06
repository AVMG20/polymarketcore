package accounts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/clientip"
	"app/support/random"
)

// better-auth's session settings: a session lives 7 days and is extended
// when less than 6 days remain (updateAge one day).
const (
	SessionLifetime = 7 * 24 * time.Hour
	sessionRefresh  = 24 * time.Hour
	cookieName      = "better-auth.session_token"
	securePrefix    = "__Secure-"
)

// CookieNames are the session cookie's two names; EncryptCookies leaves them alone.
var CookieNames = []string{cookieName, securePrefix + cookieName}

// CookieName is the session cookie's name: __Secure-better-auth.session_token on https.
func CookieName(s *services.Services) string {
	if s.SecureCookies() {
		return securePrefix + cookieName
	}

	return cookieName
}

// sign is better-call's signed cookie value: token "." base64(HMAC-SHA256(secret, token)).
func sign(secret, token string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token))

	return token + "." + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// verify returns the token of a signed cookie value, or "". The framework
// has already percent-decoded the value (better-call sent it through
// encodeURIComponent); a value still encoded is decoded once more.
func verify(secret, value string) string {
	if strings.Contains(value, "%") {
		if decoded, err := url.PathUnescape(value); err == nil {
			value = decoded
		}
	}
	dot := strings.LastIndexByte(value, '.')
	if dot < 1 {
		return ""
	}
	token, signature := value[:dot], value[dot+1:]
	if len(signature) != 44 || !strings.HasSuffix(signature, "=") {
		return ""
	}
	if !hmac.Equal([]byte(sign(secret, token)), []byte(value)) {
		return ""
	}

	return token
}

// sessionCookie sets (or with maxAge < 0 clears) the session cookie. The
// framework percent-encodes the value as it sends it, as encodeURIComponent
// did for better-call.
func sessionCookie(s *services.Services, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName(s),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	}
}

func sessionToken(r *web.Request) string {
	s := services.From(r)
	c, err := r.Cookie(CookieName(s))
	if err != nil || c.Value == "" {
		return ""
	}

	return verify(s.AuthSecret, c.Value)
}

// Session is a signed-in session.
type Session struct {
	ID        string
	Token     string
	ExpiresAt time.Time
	UserID    string
}

// StartSession creates a session row and returns its cookie.
func StartSession(r *web.Request, userID string) (*http.Cookie, error) {
	s := services.From(r)
	token := random.Alphanumeric(32)
	var ip, ua *string
	if v := clientip.Of(r.Request); v != "" {
		ip = &v
	}
	if v := r.UserAgent(); v != "" {
		ua = &v
	}
	_, err := db.Exec(r, `insert into session (id, expires_at, token, ip_address, user_agent, user_id) values (?, ?, ?, ?, ?, ?)`,
		random.Alphanumeric(32), time.Now().Add(SessionLifetime), token, ip, ua, userID)
	if err != nil {
		return nil, err
	}

	return sessionCookie(s, sign(s.AuthSecret, token), int(SessionLifetime/time.Second)), nil
}

// EndSession deletes the request's session and returns the cookie that clears it.
func EndSession(r *web.Request) (*http.Cookie, error) {
	if token := sessionToken(r); token != "" {
		if _, err := db.Exec(r, `delete from session where token = ?`, token); err != nil {
			return nil, err
		}
	}

	return sessionCookie(services.From(r), "", -1), nil
}

// RevokeSessions signs a player out everywhere, except the session with keepToken.
func RevokeSessions(ctx context.Context, userID, keepToken string) error {
	_, err := db.Exec(ctx, `delete from session where user_id = ? and token <> ?`, userID, keepToken)

	return err
}

// Middleware reads the better-auth session cookie and signs the player in for
// the request: auth.User, auth.Check and models.CurrentUser then see them. A
// session with less than six days left is extended to seven, as better-auth did.
type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.ID(r) != "" {
		return next(r)
	}
	token := sessionToken(r)
	if token == "" {
		return next(r.WithContext(auth.WithUser[models.User](r.Context(), nil)))
	}
	type row struct {
		SessionID        string
		SessionExpiresAt time.Time
		models.User
	}
	found, err := db.SelectOne[row](r, `select s.id as session_id, s.expires_at as session_expires_at, `+models.UserColumns+`
		from session s join "user" u on u.id = s.user_id where s.token = ? and s.expires_at > now()`, token)
	if db.IsNotFound(err) {
		return next(r.WithContext(auth.WithUser[models.User](r.Context(), nil)))
	}
	if err != nil {
		return web.Fail(err)
	}
	user := found.User
	res := next(r.WithContext(context.WithValue(auth.WithUser(r.Context(), &user), tokenKey{}, token)))
	if time.Until(found.SessionExpiresAt) < SessionLifetime-sessionRefresh {
		expires := time.Now().Add(SessionLifetime)
		if _, err := db.Exec(r, `update session set expires_at = ?, updated_at = now() where id = ?`, expires, found.SessionID); err == nil && !hasCookie(res, CookieName(services.From(r))) {
			s := services.From(r)
			res.WithCookie(sessionCookie(s, sign(s.AuthSecret, token), int(SessionLifetime/time.Second)))
		}
	}

	return res
}

type tokenKey struct{}

// CurrentToken is the session token of the signed-in request, or "".
func CurrentToken(ctx context.Context) string {
	token, _ := ctx.Value(tokenKey{}).(string)

	return token
}

func hasCookie(res *web.Response, name string) bool {
	for _, c := range res.Cookies() {
		if c.Name == name {
			return true
		}
	}

	return false
}
