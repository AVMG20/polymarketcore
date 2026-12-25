// Package models holds the rows of the hub's tables. Queries are written in
// SQL (the economy relies on row locks, conditional writes and upserts that
// read best as SQL), and scan into these structs by column name.
package models

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/auth"
)

// User is a player. Ids are better-auth's 32-character text ids.
type User struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	EmailVerified  bool      `json:"emailVerified"`
	Image          *string   `json:"image"`
	Gems           int       `json:"gems"`
	Role           string    `json:"role"`
	ClaimedThrough *string   `json:"claimedThrough"`
	WelcomeGranted bool      `json:"welcomeGranted"`
	Emblem         *string   `json:"emblem"`
	Prestige       int       `json:"prestige"`
	GameOrder      TextArray `json:"gameOrder"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// UserColumns selects a User (claimed_through as YYYY-MM-DD text).
const UserColumns = `u.id, u.name, u.email, u.email_verified, u.image, u.gems, u.role, u.claimed_through::text as claimed_through,
	u.welcome_granted, u.emblem, u.prestige, u.game_order, u.created_at, u.updated_at`

// CurrentUser is the signed-in player, or nil for a guest.
func CurrentUser(ctx context.Context) *User {
	if auth.ID(ctx) == "" {
		return nil
	}

	return auth.User[User](ctx)
}

// App is a connected deployment on one origin with one API key.
type App struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	BaseURL           string     `json:"baseUrl"`
	ReturnURLPrefixes TextArray  `json:"returnUrlPrefixes"`
	RepoURL           *string    `json:"repoUrl"`
	APIKeyHash        string     `json:"-"`
	Status            string     `json:"status"`
	DisabledByAdmin   bool       `json:"disabledByAdmin"`
	OwnerUserID       *string    `json:"ownerUserId"`
	Verified          bool       `json:"verified"`
	VerifiedAt        *time.Time `json:"verifiedAt"`
	LastSeenAt        *time.Time `json:"lastSeenAt"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// AppColumns selects an App.
const AppColumns = `a.id, a.name, a.base_url, a.return_url_prefixes, a.repo_url, a.api_key_hash, a.status, a.disabled_by_admin,
	a.owner_user_id, a.verified, a.verified_at, a.last_seen_at, a.created_at`

// Game is a playable game declared by its app's manifest. Never deleted: retired.
type Game struct {
	Slug        string     `json:"slug"`
	AppID       string     `json:"appId"`
	Name        string     `json:"name"`
	Tagline     *string    `json:"tagline"`
	Description *string    `json:"description"`
	PlayPath    string     `json:"playPath"`
	Icon        *string    `json:"icon"`
	Cover       *string    `json:"cover"`
	Video       *string    `json:"video"`
	Accent      *string    `json:"accent"`
	Position    int        `json:"position"`
	Visibility  string     `json:"visibility"`
	RetiredAt   *time.Time `json:"retiredAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// GameColumns selects a Game.
const GameColumns = `g.slug, g.app_id, g.name, g.tagline, g.description, g.play_path, g.icon, g.cover, g.video, g.accent, g.position,
	g.visibility, g.retired_at, g.created_at, g.updated_at`

// GameStar is level `position` (1-10) of a game. Retired, never deleted.
type GameStar struct {
	Game        string     `json:"game"`
	Key         string     `json:"key"`
	Position    int        `json:"position"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	RetiredAt   *time.Time `json:"retiredAt"`
}

// PlayerStar is a player's level in one game: the game's current verdict.
// best_stars is the highest level reached; paid_best the level up to which
// bounties were paid (it trails best_stars while the app is unverified, and
// may sit above it where a game's old bests were reset).
type PlayerStar struct {
	UserID    string    `json:"userId"`
	Game      string    `json:"game"`
	Stars     int       `json:"stars"`
	BestStars int       `json:"bestStars"`
	PaidBest  int       `json:"paidBest"`
	Seq       int64     `json:"seq"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// GemSpend is an app's spend, unique per (app, idempotency key).
type GemSpend struct {
	ID             string     `json:"id"`
	AppID          string     `json:"appId"`
	IdempotencyKey string     `json:"idempotencyKey"`
	UserID         string     `json:"userId"`
	Game           string     `json:"game"`
	Amount         int        `json:"amount"`
	Reason         *string    `json:"reason"`
	GemsAfter      int        `json:"gemsAfter"`
	RefundedAt     *time.Time `json:"refundedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// TextArray is a Postgres text[] column.
type TextArray []string

// Value writes the array as a Postgres array literal.
func (a TextArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	parts := make([]string, len(a))
	for i, s := range a {
		parts[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// Scan reads a Postgres array literal like {a,"b c"}.
func (a *TextArray) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case nil:
		*a = nil

		return nil
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("models: can't scan %T into TextArray", src)
	}
	if len(text) < 2 || text[0] != '{' || text[len(text)-1] != '}' {
		return fmt.Errorf("models: %q is not an array literal", text)
	}
	out := TextArray{}
	body := text[1 : len(text)-1]
	for i := 0; i < len(body); {
		var item strings.Builder
		if body[i] == '"' {
			i++
			for i < len(body) && body[i] != '"' {
				if body[i] == '\\' && i+1 < len(body) {
					i++
				}
				item.WriteByte(body[i])
				i++
			}
			i++
		} else {
			for i < len(body) && body[i] != ',' {
				item.WriteByte(body[i])
				i++
			}
		}
		out = append(out, item.String())
		i++
	}
	*a = out

	return nil
}
