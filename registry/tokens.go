package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/appurls"
	"app/economy"
	"app/models"
	"app/support/apierr"
	"app/support/check"
	"app/support/jsjson"
	"app/support/random"
)

// DeveloperTokenPrefix starts every developer token.
const DeveloperTokenPrefix = "pnxd_"

// DeveloperToken is a token as listed (never the token itself).
type DeveloperToken struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Prefix     string       `json:"prefix"`
	LastUsedAt *jsjson.Time `json:"lastUsedAt"`
	CreatedAt  jsjson.Time  `json:"createdAt"`
}

type tokenRow struct {
	ID          string
	Name        string
	TokenPrefix string
	LastUsedAt  *time.Time
	CreatedAt   time.Time
}

func (t tokenRow) listed() DeveloperToken {
	return DeveloperToken{ID: t.ID, Name: t.Name, Prefix: t.TokenPrefix, LastUsedAt: jsjson.NullTime(t.LastUsedAt), CreatedAt: jsjson.Time{Time: t.CreatedAt}}
}

// ListTokens lists a player's active tokens, newest first.
func ListTokens(ctx context.Context, userID string) ([]DeveloperToken, error) {
	rows, err := db.Select[tokenRow](ctx, `select id, name, token_prefix, last_used_at, created_at from developer_tokens
		where user_id = ? and revoked_at is null order by created_at desc`, userID)
	if err != nil {
		return nil, err
	}
	out := make([]DeveloperToken, len(rows))
	for i, r := range rows {
		out[i] = r.listed()
	}

	return out, nil
}

// CreateToken creates a token; the plaintext comes back once. Lock-then-read:
// the owner row is locked before counting, so parallel creates can't pass the limit.
func CreateToken(ctx context.Context, userID, name string) (DeveloperToken, string, error) {
	secret := DeveloperTokenPrefix + random.Token(32)
	row, err := db.TransactionValue(ctx, func(ctx context.Context) (tokenRow, error) {
		if _, err := db.Exec(ctx, `select id from "user" where id = ? for update`, userID); err != nil {
			return tokenRow{}, err
		}
		active, err := db.SelectOne[int](ctx, `select count(*)::int from developer_tokens where user_id = ? and revoked_at is null`, userID)
		if err != nil {
			return tokenRow{}, err
		}
		if active >= economy.MaxDeveloperTokens {
			return tokenRow{}, apierr.BadRequest(fmt.Sprintf("You have %d active tokens, the maximum: revoke one first", economy.MaxDeveloperTokens))
		}

		return db.SelectOne[tokenRow](ctx, `insert into developer_tokens (id, user_id, name, token_hash, token_prefix) values (?, ?, ?, ?, ?)
			returning id, name, token_prefix, last_used_at, created_at`, random.ID(), userID, name, HashKey(secret), secret[:len(DeveloperTokenPrefix)+4])
	})
	if err != nil {
		return DeveloperToken{}, "", err
	}

	return row.listed(), secret, nil
}

// RevokeToken revokes one of the player's tokens; it stops working at once.
func RevokeToken(ctx context.Context, userID, tokenID string) error {
	res, err := db.Exec(ctx, `update developer_tokens set revoked_at = now() where id = ? and user_id = ? and revoked_at is null`, tokenID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apierr.NotFound("Token not found (or already revoked)")
	}

	return nil
}

// Developer is the player behind a developer token.
type Developer struct {
	UserID  string
	TokenID string
}

// AuthenticateDeveloper resolves "Authorization: Bearer pnxd_…" to its owner, or 401.
func AuthenticateDeveloper(ctx context.Context, header string) (*Developer, error) {
	token, ok := bearer(header)
	if !ok {
		return nil, apierr.Unauthorized(`Missing developer token: send "Authorization: Bearer pnxd_…" (create one at /settings/developer)`)
	}
	if !strings.HasPrefix(token, DeveloperTokenPrefix) {
		return nil, apierr.Unauthorized("Developer endpoints take a developer token (pnxd_…), not an app API key")
	}
	type row struct {
		ID     string
		UserID string
	}
	found, err := db.SelectOne[row](ctx, `select id, user_id from developer_tokens where token_hash = ? and revoked_at is null`, HashKey(token))
	if db.IsNotFound(err) {
		return nil, apierr.Unauthorized("Invalid or revoked developer token")
	}
	if err != nil {
		return nil, err
	}
	// At most one write per token per minute.
	if _, err := db.Exec(ctx, `update developer_tokens set last_used_at = now() where id = ? and (last_used_at is null or last_used_at < now() - interval '1 minute')`, found.ID); err != nil {
		return nil, err
	}

	return &Developer{UserID: found.UserID, TokenID: found.ID}, nil
}

// BootstrapApp is one entry of BOOTSTRAP_APPS, checked.
type BootstrapApp struct {
	ID                string
	Name              string
	BaseURL           string
	ReturnURLPrefixes []string
	KeyHash           string
}

// PublicDevKeys are keys that are public (the dev seed's) and must never become production keys.
var PublicDevKeys = []string{"pnx_dev_casino_key_change_me"}

// ParseBootstrapApps reads BOOTSTRAP_APPS: a JSON array of { id, name,
// baseUrl, returnUrlPrefixes?, key }. It fails, naming the entry and field,
// on anything invalid, so a typo stops the server instead of booting a hub
// without its casino.
func ParseBootstrapApps(raw string, rules appurls.Rules) ([]BootstrapApp, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var data any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("BOOTSTRAP_APPS is not valid JSON: %w", err)
	}
	fail := func(err error) ([]BootstrapApp, error) {
		return nil, fmt.Errorf("BOOTSTRAP_APPS%s", strings.TrimPrefix(err.Error(), "BOOTSTRAP_APPS"))
	}
	list, err := check.Value{Path: "BOOTSTRAP_APPS", V: data, Set: true}.Array("BOOTSTRAP_APPS must be a JSON array")
	if err != nil {
		return fail(err)
	}
	seen := map[string]bool{}
	out := []BootstrapApp{}
	for i := range list.Items {
		entry, err := list.Item(i).Object("")
		if err != nil {
			return fail(err)
		}
		for key := range entry.Fields() {
			if !slices.Contains([]string{"id", "name", "baseUrl", "returnUrlPrefixes", "key"}, key) {
				return fail(check.Fail(entry.Path, fmt.Sprintf("Unrecognized key: %q", key)))
			}
		}
		id, err := entry.Field("id").String("id is required", check.Matches(SlugPattern).Msg("id must match [a-z0-9-]{2,40}"))
		if err != nil {
			return fail(err)
		}
		name, err := entry.Field("name").String("name is required", check.Trim(), check.MinLen(1).Msg("name must not be empty"), check.MaxLen(60).Msg("name must be at most 60 characters"))
		if err != nil {
			return fail(err)
		}
		base, err := entry.Field("baseUrl").String("baseUrl is required")
		if err != nil {
			return fail(err)
		}
		var prefixes []string
		if field := entry.Field("returnUrlPrefixes"); !field.Undefined() {
			arr, err := field.Array("")
			if err == nil {
				prefixes, err = arr.Strings("")
			}
			if err == nil {
				err = arr.Check("", check.MinItems(1), check.MaxItems(20))
			}
			if err != nil {
				return fail(err)
			}
		}
		key, err := entry.Field("key").String("key is required (the app's PNX_APP_KEY)",
			check.Matches(bootstrapKey).Msg("key must be pnx_ followed by at least 24 letters, digits, - or _ (openssl rand -hex 32)"))
		if err != nil {
			return fail(err)
		}
		if seen[id] {
			return nil, fmt.Errorf("BOOTSTRAP_APPS[%d].id: %s is listed twice", i, id)
		}
		seen[id] = true
		if rules.Production && slices.Contains(PublicDevKeys, key) {
			return nil, fmt.Errorf("BOOTSTRAP_APPS[%d].key: the public dev key must not be used in production", i)
		}
		normalized, list, problem := appurls.AppURLs(base, prefixes, rules)
		if problem != "" {
			return nil, fmt.Errorf("BOOTSTRAP_APPS[%d]: %s", i, problem)
		}
		out = append(out, BootstrapApp{ID: id, Name: name, BaseURL: normalized, ReturnURLPrefixes: list, KeyHash: HashKey(key)})
	}

	return out, nil
}

var bootstrapKey = regexp.MustCompile(`^pnx_[A-Za-z0-9_-]{24,200}$`)

// BootstrapOutcome says what happened to one bootstrap app.
type BootstrapOutcome string

const (
	BootstrapCreated  BootstrapOutcome = "created"
	BootstrapExists   BootstrapOutcome = "exists"
	BootstrapKeyInUse BootstrapOutcome = "key-in-use"
)

// Bootstrap creates every listed app that doesn't exist yet: verified, active
// and without an owner. ON CONFLICT DO NOTHING (on the id and the key hash)
// makes it idempotent and safe when several processes start at once; an
// existing app is never changed, so key rotations on /admin/apps stick.
func Bootstrap(ctx context.Context, list []BootstrapApp) (map[string]BootstrapOutcome, error) {
	out := map[string]BootstrapOutcome{}
	for _, app := range list {
		res, err := db.Exec(ctx, `insert into apps (id, name, base_url, return_url_prefixes, api_key_hash, status, owner_user_id, verified, verified_at)
			values (?, ?, ?, ?::text[], ?, 'active', null, true, now()) on conflict do nothing`,
			app.ID, app.Name, app.BaseURL, models.TextArray(app.ReturnURLPrefixes), app.KeyHash)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			out[app.ID] = BootstrapCreated

			continue
		}
		exists, err := db.SelectOne[bool](ctx, `select exists(select 1 from apps where id = ?)`, app.ID)
		if err != nil {
			return nil, err
		}
		out[app.ID] = BootstrapKeyInUse
		if exists {
			out[app.ID] = BootstrapExists
		}
	}

	return out, nil
}
