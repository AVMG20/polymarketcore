package accounts

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/models"
	"app/services"
	"app/support/random"
)

// Discord login with better-auth's settings: scopes identify and email,
// prompt none (no PKCE: better-auth's Discord provider sent none), and the
// redirect URI registered at Discord, <BETTER_AUTH_URL>/api/auth/callback/discord,
// which must not change.
const (
	discordAuthorize = "https://discord.com/api/oauth2/authorize"
	// CallbackPath is the path of the redirect URI registered at Discord.
	CallbackPath = "/api/auth/callback/discord"
)

// Discord's token and profile endpoints (tests point them at a fake Discord).
var (
	DiscordTokenURL = "https://discord.com/api/oauth2/token"
	DiscordUserURL  = "https://discord.com/api/users/@me"
)

// Pending is a Discord login waiting for its callback, kept in the session.
type Pending struct {
	State string `json:"state"`
	// CallbackURL is the in-app path to land on afterwards.
	CallbackURL string `json:"callbackURL"`
	// LinkUserID is set when a signed-in player links Discord to their account.
	LinkUserID string `json:"linkUserId"`
	// LinkEmail is that player's email, which the Discord account must match.
	LinkEmail string `json:"linkEmail"`
}

// PendingKey is where the pending login lives in the session.
const PendingKey = "_discord_login"

// Login errors, in the words better-auth used in its error redirects.
var (
	ErrState           = errors.New("state_mismatch")
	ErrDenied          = errors.New("access_denied")
	ErrNoEmail         = errors.New("email_not_found")
	ErrNotLinked       = errors.New("account_not_linked")
	ErrUnableToLink    = errors.New("unable_to_link_account")
	ErrEmailMismatch   = errors.New("email_doesn't_match")
	ErrLinkedElsewhere = errors.New("account_already_linked_to_different_user")
)

// RedirectURI is the callback URL Discord sends players back to: better-auth's
// <BETTER_AUTH_URL>/api/auth/callback/discord (see services.AuthBase).
func RedirectURI(authBase string) string {
	return strings.TrimRight(authBase, "/") + CallbackPath
}

// StartDiscord returns Discord's authorization URL and the pending login,
// with the parameters better-auth sent, in its order.
func StartDiscord(d *services.Discord, authBase, callbackURL string, link *models.User) (string, Pending) {
	pending := Pending{State: random.Alphanumeric(32), CallbackURL: callbackURL}
	if link != nil {
		pending.LinkUserID, pending.LinkEmail = link.ID, link.Email
	}
	params := []string{
		"response_type=code",
		"client_id=" + url.QueryEscape(d.ClientID),
		"state=" + url.QueryEscape(pending.State),
		"scope=" + url.QueryEscape("identify email"),
		"redirect_uri=" + url.QueryEscape(RedirectURI(authBase)),
		"prompt=none",
	}

	return discordAuthorize + "?" + strings.Join(params, "&"), pending
}

// DiscordProfile is what Discord says about the player.
type DiscordProfile struct {
	ID            string
	Name          string
	Email         string
	EmailVerified bool
	Image         string
	tokens        tokens
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

// FinishDiscord checks the callback against the pending login, exchanges the code and reads the profile.
func FinishDiscord(ctx context.Context, s *services.Services, pending Pending, query url.Values, authBase string) (*DiscordProfile, error) {
	if reason := query.Get("error"); reason != "" {
		if reason == "access_denied" {
			return nil, ErrDenied
		}

		return nil, fmt.Errorf("discord returned %s: %s", reason, query.Get("error_description"))
	}
	if pending.State == "" || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 || query.Get("code") == "" {
		return nil, ErrState
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {query.Get("code")},
		"redirect_uri":  {RedirectURI(authBase)},
		"client_id":     {s.Discord.ClientID},
		"client_secret": {s.Discord.ClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, DiscordTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var issued tokens
	if err := send(s.HTTP, req, &issued); err != nil || issued.AccessToken == "" {
		return nil, fmt.Errorf("discord token exchange failed: %v", err)
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, DiscordUserURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+issued.AccessToken)
	var user struct {
		ID            string  `json:"id"`
		Username      string  `json:"username"`
		GlobalName    *string `json:"global_name"`
		Discriminator string  `json:"discriminator"`
		Email         string  `json:"email"`
		Verified      bool    `json:"verified"`
		Avatar        *string `json:"avatar"`
	}
	if err := send(s.HTTP, req, &user); err != nil {
		return nil, fmt.Errorf("reading the discord profile failed: %w", err)
	}

	name := user.Username
	if user.GlobalName != nil && *user.GlobalName != "" {
		name = *user.GlobalName
	}

	return &DiscordProfile{ID: user.ID, Name: name, Email: user.Email, EmailVerified: user.Verified, Image: discordAvatar(user.ID, user.Avatar, user.Discriminator), tokens: issued}, nil
}

// discordAvatar is the avatar URL better-auth stored.
func discordAvatar(id string, avatar *string, discriminator string) string {
	if avatar == nil || *avatar == "" {
		index := 0
		if discriminator == "0" || discriminator == "" {
			n, _ := new(big.Int).SetString(id, 10)
			if n != nil {
				index = int(new(big.Int).Rsh(n, 22).Int64() % 6)
			}
		} else if d, err := strconv.Atoi(discriminator); err == nil {
			index = d % 5
		}

		return fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", index)
	}
	format := "png"
	if strings.HasPrefix(*avatar, "a_") {
		format = "gif"
	}

	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.%s", id, *avatar, format)
}

func send(client *http.Client, req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("HTTP %d: %.200s", res.StatusCode, body)
	}

	return json.Unmarshal(body, out)
}

func (p *DiscordProfile) expiresAt() *time.Time {
	if p.tokens.ExpiresIn <= 0 {
		return nil
	}
	t := time.Now().Add(time.Duration(p.tokens.ExpiresIn) * time.Second)

	return &t
}

func (p *DiscordProfile) scope() string {
	return strings.Join(strings.Fields(p.tokens.Scope), ",")
}

// DiscordUser finds or creates the player for a Discord login, with
// better-auth's rules: an account already linked logs its player in; an
// email that belongs to a player who never linked Discord is refused unless
// both sides verified the address; otherwise a new player is created.
func DiscordUser(ctx context.Context, p *DiscordProfile) (models.User, bool, error) {
	if p.Email == "" {
		return models.User{}, false, ErrNoEmail
	}
	linked, err := db.SelectOne[models.User](ctx, `select `+models.UserColumns+` from account a join "user" u on u.id = a.user_id
		where a.provider_id = 'discord' and a.account_id = ?`, p.ID)
	if err == nil {
		_, err := db.Exec(ctx, `update account set access_token = ?, refresh_token = ?, access_token_expires_at = ?, scope = ?, updated_at = now()
			where provider_id = 'discord' and account_id = ?`, p.tokens.AccessToken, nullable(p.tokens.RefreshToken), p.expiresAt(), p.scope(), p.ID)

		return linked, false, err
	}
	if !db.IsNotFound(err) {
		return models.User{}, false, err
	}

	byEmail, err := db.SelectOne[models.User](ctx, `select `+models.UserColumns+` from "user" u where u.email = ?`, strings.ToLower(p.Email))
	if err == nil {
		if !p.EmailVerified || !byEmail.EmailVerified {
			return models.User{}, false, ErrNotLinked
		}
		if err := linkAccount(ctx, byEmail.ID, p); err != nil {
			return models.User{}, false, err
		}

		return byEmail, false, nil
	}
	if !db.IsNotFound(err) {
		return models.User{}, false, err
	}

	image := p.Image
	user, err := db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		user, err := CreateUser(ctx, NewUser{Name: p.Name, Email: p.Email, EmailVerified: p.EmailVerified, Image: &image})
		if err != nil {
			return models.User{}, err
		}

		return user, linkAccount(ctx, user.ID, p)
	})
	if err != nil {
		return models.User{}, false, err
	}
	welcome(ctx, user.ID)

	return user, true, nil
}

// LinkDiscord links a Discord account to a signed-in player (settings): the
// Discord email must be verified and match theirs, and the account must not
// belong to someone else.
func LinkDiscord(ctx context.Context, pending Pending, p *DiscordProfile) error {
	if !p.EmailVerified {
		return ErrUnableToLink
	}
	if !strings.EqualFold(p.Email, pending.LinkEmail) {
		return ErrEmailMismatch
	}
	owner, err := db.SelectOne[string](ctx, `select user_id from account where provider_id = 'discord' and account_id = ?`, p.ID)
	switch {
	case err == nil && owner != pending.LinkUserID:
		return ErrLinkedElsewhere
	case err == nil:
		_, err := db.Exec(ctx, `update account set access_token = ?, refresh_token = ?, access_token_expires_at = ?, scope = ?, updated_at = now()
			where provider_id = 'discord' and account_id = ?`, p.tokens.AccessToken, nullable(p.tokens.RefreshToken), p.expiresAt(), p.scope(), p.ID)

		return err
	case !db.IsNotFound(err):
		return err
	}

	return linkAccount(ctx, pending.LinkUserID, p)
}

func linkAccount(ctx context.Context, userID string, p *DiscordProfile) error {
	_, err := db.Exec(ctx, `insert into account (id, account_id, provider_id, user_id, access_token, refresh_token, access_token_expires_at, scope)
		values (?, ?, 'discord', ?, ?, ?, ?, ?)`, random.Alphanumeric(32), p.ID, userID, p.tokens.AccessToken, nullable(p.tokens.RefreshToken), p.expiresAt(), p.scope())

	return err
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
