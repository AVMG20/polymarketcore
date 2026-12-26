// Package registry is the app registry: apps and their API keys, the games
// their manifests declare, the players connected to them, developer tokens
// and the first-party apps from BOOTSTRAP_APPS. The admin pages, the
// developer API and the app API share it. Every URL goes through appurls;
// errors say which field to fix.
package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/appurls"
	"app/economy"
	"app/models"
	"app/support/apierr"
	"app/support/jsjson"
	"app/support/random"
	"app/support/whatwg"
)

// SlugPattern is what game slugs and app ids look like.
var SlugPattern = regexp.MustCompile(`^[a-z0-9-]{2,40}$`)

// HashKey is the SHA-256 hex of an API key or developer token; only the hash is stored.
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))

	return hex.EncodeToString(sum[:])
}

// NewAPIKey is a fresh plaintext app key: pnx_ + 32 random bytes. Shown once.
func NewAPIKey() string {
	return "pnx_" + random.Token(32)
}

// Origin is an app's origin (scheme, host and port) from its base URL.
func Origin(baseURL string) string {
	u, err := whatwg.Parse(baseURL)
	if err != nil {
		return baseURL
	}

	return u.Origin()
}

// Owner is an app's owner as AppInfo shows it.
type Owner struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Image *string `json:"image"`
}

// AppInfo is a registered app as its owner and admins see it (contract §2a App).
type AppInfo struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	BaseURL           string       `json:"baseUrl"`
	ReturnURLPrefixes []string     `json:"returnUrlPrefixes"`
	RepoURL           *string      `json:"repoUrl"`
	Status            string       `json:"status"`
	DisabledByAdmin   bool         `json:"disabledByAdmin"`
	Verified          bool         `json:"verified"`
	VerifiedAt        *jsjson.Time `json:"verifiedAt"`
	Owner             *Owner       `json:"owner"`
	CreatedAt         jsjson.Time  `json:"createdAt"`
	Games             int          `json:"games"`
	LastSeenAt        *jsjson.Time `json:"lastSeenAt"`
}

// AvatarURL is the player's avatar for other apps; set by the emblem package
// (their emblem SVG, else their image) so registry needn't import it.
var AvatarURL = func(ctx context.Context, id string, image, emblem *string) *string { return image }

type appRow struct {
	models.App
	OwnerName   *string `db:"owner_name"`
	OwnerImage  *string `db:"owner_image"`
	OwnerEmblem *string `db:"owner_emblem"`
	GameCount   int     `db:"game_count"`
}

const appInfoQuery = `select ` + models.AppColumns + `, o.name as owner_name, o.image as owner_image, o.emblem as owner_emblem,
	(select count(*)::int from games g where g.app_id = a.id) as game_count
	from apps a left join "user" o on o.id = a.owner_user_id`

func toInfo(ctx context.Context, r appRow) AppInfo {
	info := AppInfo{
		ID:                r.ID,
		Name:              r.Name,
		BaseURL:           r.BaseURL,
		ReturnURLPrefixes: []string(r.ReturnURLPrefixes),
		RepoURL:           r.RepoURL,
		Status:            r.Status,
		DisabledByAdmin:   r.DisabledByAdmin,
		Verified:          r.Verified,
		VerifiedAt:        jsjson.NullTime(r.VerifiedAt),
		CreatedAt:         jsjson.Time{Time: r.CreatedAt},
		Games:             r.GameCount,
		LastSeenAt:        jsjson.NullTime(r.LastSeenAt),
	}
	if info.ReturnURLPrefixes == nil {
		info.ReturnURLPrefixes = []string{}
	}
	if r.OwnerName != nil && r.OwnerUserID != nil {
		info.Owner = &Owner{ID: *r.OwnerUserID, Name: *r.OwnerName, Image: AvatarURL(ctx, *r.OwnerUserID, r.OwnerImage, r.OwnerEmblem)}
	}

	return info
}

// ListApps lists apps as AppInfo, oldest first; with an owner, only theirs.
func ListApps(ctx context.Context, ownerUserID string) ([]AppInfo, error) {
	query, args := appInfoQuery, []any{}
	if ownerUserID != "" {
		query += ` where a.owner_user_id = ?`
		args = append(args, ownerUserID)
	}
	rows, err := db.Select[appRow](ctx, query+` order by a.created_at asc`, args...)
	if err != nil {
		return nil, err
	}
	out := make([]AppInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, toInfo(ctx, r))
	}

	return out, nil
}

// Info is one app as AppInfo, or 404.
func Info(ctx context.Context, appID string) (AppInfo, error) {
	row, err := db.SelectOne[appRow](ctx, appInfoQuery+` where a.id = ?`, appID)
	if db.IsNotFound(err) {
		return AppInfo{}, apierr.NotFound("App " + appID + " not found")
	}
	if err != nil {
		return AppInfo{}, err
	}

	return toInfo(ctx, row), nil
}

// Find is an app by id, or nil.
func Find(ctx context.Context, appID string) (*models.App, error) {
	app, err := db.SelectOne[models.App](ctx, `select `+models.AppColumns+` from apps a where a.id = ?`, appID)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &app, err
}

// ActiveApp is an active app by id, or 404 "App not found".
func ActiveApp(ctx context.Context, appID string) (*models.App, error) {
	app, err := Find(ctx, appID)
	if err != nil {
		return nil, err
	}
	if app == nil || app.Status != "active" {
		return nil, apierr.NotFound("App not found")
	}

	return app, nil
}

// OwnedApp is an app of userID, or 404 (not 403, so ids of others' apps don't leak).
func OwnedApp(ctx context.Context, userID, appID string) (*models.App, error) {
	app, err := db.SelectOne[models.App](ctx, `select `+models.AppColumns+` from apps a where a.id = ? and a.owner_user_id = ?`, appID, userID)
	if db.IsNotFound(err) {
		return nil, apierr.NotFound(fmt.Sprintf("App %s not found among your apps (GET /api/v1/developer/apps lists them)", appID))
	}

	return &app, err
}

// ManagedApp is the app userID may manage in the hub: their own, or any app for an admin. 404 otherwise.
func ManagedApp(ctx context.Context, userID string, admin bool, appID string) (*models.App, error) {
	if !admin {
		return OwnedApp(ctx, userID, appID)
	}
	app, err := Find(ctx, appID)
	if err == nil && app == nil {
		err = apierr.NotFound("App " + appID + " not found")
	}

	return app, err
}

// Authenticate resolves "Authorization: Bearer <key>" to an active app, or 401.
func Authenticate(ctx context.Context, header string) (*models.App, error) {
	key, ok := bearer(header)
	if !ok {
		return nil, apierr.Unauthorized(`Missing app API key: send "Authorization: Bearer <app api key>"`)
	}
	app, err := db.SelectOne[models.App](ctx, `select `+models.AppColumns+` from apps a where a.api_key_hash = ?`, HashKey(key))
	if db.IsNotFound(err) {
		return nil, apierr.Unauthorized("Invalid app API key: it was rotated, mistyped, or is a developer token (pnxd_) used on an app endpoint")
	}
	if err != nil {
		return nil, err
	}
	if app.Status != "active" {
		return nil, apierr.Unauthorized(fmt.Sprintf("App %s is disabled", app.ID))
	}

	return &app, nil
}

var bearerPattern = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)

func bearer(header string) (string, bool) {
	m := bearerPattern.FindStringSubmatch(header)
	if m == nil {
		return "", false
	}

	return m[1], true
}

// MarkSeen records an /api/v1 call, at most one write a minute.
func MarkSeen(ctx context.Context, appID string) error {
	_, err := db.Exec(ctx, `update apps set last_seen_at = now() where id = ? and (last_seen_at is null or last_seen_at < now() - interval '1 minute')`, appID)

	return err
}

// URLRules are the URL rules of this environment: production requires https.
var URLRules = appurls.Rules{}

// NewApp is what registering an app takes.
type NewApp struct {
	ID                string
	Name              string
	BaseURL           any
	ReturnURLPrefixes []string
	RepoURL           *string
	OwnerUserID       string
	// LimitOwner enforces MaxDeveloperApps active apps for the owner (developer API, hub UI).
	LimitOwner bool
}

// Register registers an app and returns it with its plaintext key, shown once.
// For a limited owner the owner row is locked before counting, so parallel
// creates can't pass the limit.
func Register(ctx context.Context, input NewApp) (string, string, error) {
	base, prefixes, problem := appurls.AppURLs(input.BaseURL, input.ReturnURLPrefixes, URLRules)
	if problem != "" {
		return "", "", apierr.BadRequest(problem)
	}
	key := NewAPIKey()
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if input.LimitOwner {
			if _, err := db.Exec(ctx, `select id from "user" where id = ? for update`, input.OwnerUserID); err != nil {
				return err
			}
			owned, err := db.SelectOne[int](ctx, `select count(*)::int from apps where owner_user_id = ? and status <> 'disabled'`, input.OwnerUserID)
			if err != nil {
				return err
			}
			if owned >= economy.MaxDeveloperApps {
				return apierr.BadRequest(fmt.Sprintf("You already have %d active apps, the maximum: DELETE one you no longer need", economy.MaxDeveloperApps))
			}
		}
		res, err := db.Exec(ctx, `insert into apps (id, name, base_url, return_url_prefixes, repo_url, api_key_hash, owner_user_id)
			values (?, ?, ?, ?::text[], ?, ?, ?) on conflict (id) do nothing`,
			input.ID, input.Name, base, models.TextArray(prefixes), input.RepoURL, HashKey(key), input.OwnerUserID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return apierr.Conflict(fmt.Sprintf("App id %s is taken: choose another id", input.ID))
		}

		return nil
	})

	return input.ID, key, err
}

// Changes are optional app edits; nil leaves a field alone.
type Changes struct {
	Name              *string
	BaseURL           *string
	ReturnURLPrefixes []string
	RepoURL           **string
	Status            *string
	DisabledByAdmin   *bool
}

// Update applies name, URL, repo URL and status changes. A new baseUrl
// re-checks the stored prefixes against its origin unless new prefixes come with it.
func Update(ctx context.Context, app *models.App, c Changes) (*models.App, error) {
	sets, args := []string{}, []any{}
	if c.Name != nil {
		sets, args = append(sets, "name = ?"), append(args, *c.Name)
	}
	if c.RepoURL != nil {
		sets, args = append(sets, "repo_url = ?"), append(args, *c.RepoURL)
	}
	if c.Status != nil {
		sets, args = append(sets, "status = ?"), append(args, *c.Status)
	}
	if c.DisabledByAdmin != nil {
		sets, args = append(sets, "disabled_by_admin = ?"), append(args, *c.DisabledByAdmin)
	}
	if c.BaseURL != nil || c.ReturnURLPrefixes != nil {
		var base any = app.BaseURL
		if c.BaseURL != nil {
			base = *c.BaseURL
		}
		prefixes := []string(app.ReturnURLPrefixes)
		if c.ReturnURLPrefixes != nil {
			prefixes = c.ReturnURLPrefixes
		}
		normalized, list, problem := appurls.AppURLs(base, prefixes, URLRules)
		if problem != "" {
			return nil, apierr.BadRequest(problem)
		}
		sets, args = append(sets, "base_url = ?", "return_url_prefixes = ?::text[]"), append(args, normalized, models.TextArray(list))
	}
	if len(sets) == 0 {
		return nil, apierr.BadRequest("Nothing to update: send at least one of name, baseUrl, returnUrlPrefixes, repoUrl")
	}
	updated, err := db.SelectOne[models.App](ctx, `update apps a set `+strings.Join(sets, ", ")+` where a.id = ? returning `+models.AppColumns, append(args, app.ID)...)

	return &updated, err
}

// SetOwnStatus lets an owner switch their app on or off. An app an admin
// disabled stays off, and switching on counts toward MaxDeveloperApps (app,
// then owner row locked, so parallel enables can't pass the limit).
func SetOwnStatus(ctx context.Context, userID, appID, status string) (*models.App, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.App, error) {
		// Lock order: the app row, then its owner.
		app, err := db.SelectOne[models.App](ctx, `select `+models.AppColumns+` from apps a where a.id = ? and a.owner_user_id = ? for update`, appID, userID)
		if db.IsNotFound(err) {
			return nil, apierr.NotFound(fmt.Sprintf("App %s not found among your apps", appID))
		}
		if err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, `select id from "user" where id = ? for update`, userID); err != nil {
			return nil, err
		}
		if app.Status == status {
			return &app, nil
		}
		if status == "active" {
			if app.DisabledByAdmin {
				return nil, apierr.Forbidden("An admin disabled this app: ask an admin to enable it")
			}
			owned, err := db.SelectOne[int](ctx, `select count(*)::int from apps where owner_user_id = ? and status <> 'disabled'`, userID)
			if err != nil {
				return nil, err
			}
			if owned >= economy.MaxDeveloperApps {
				return nil, apierr.BadRequest(fmt.Sprintf("You already have %d active apps, the maximum: disable one first", economy.MaxDeveloperApps))
			}
		}
		updated, err := db.SelectOne[models.App](ctx, `update apps a set status = ? where a.id = ? returning `+models.AppColumns, status, appID)

		return &updated, err
	})
}

// RotateKey replaces an app's key; the old one stops working at once.
func RotateKey(ctx context.Context, appID string) (string, error) {
	key := NewAPIKey()
	res, err := db.Exec(ctx, `update apps set api_key_hash = ? where id = ?`, HashKey(key), appID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", apierr.NotFound("App " + appID + " not found")
	}

	return key, nil
}

// Offline reports whether an app wasn't seen for AppOfflineAfterHours.
func Offline(lastSeenAt *time.Time, now time.Time) bool {
	return lastSeenAt == nil || now.Sub(*lastSeenAt) > economy.AppOfflineAfterHours*time.Hour
}

// RecordConnection records that the hub minted a launch token for the player and app.
func RecordConnection(ctx context.Context, userID, appID string) error {
	_, err := db.Exec(ctx, `insert into app_connections (user_id, app_id) values (?, ?)
		on conflict (user_id, app_id) do update set last_at = now()`, userID, appID)

	return err
}

// AssertConnected is 403 unless the player connected to the app (got a launch token for it).
func AssertConnected(ctx context.Context, appID, userID string) error {
	found, err := db.SelectOne[bool](ctx, `select exists(select 1 from app_connections where app_id = ? and user_id = ?)`, appID, userID)
	if err != nil {
		return err
	}
	if !found {
		return apierr.Forbidden("Player has not connected to this app: they must open it through the hub (iframe launch or /connect) first")
	}

	return nil
}
