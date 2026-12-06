// Package tests boots the hub against a real PostgreSQL test database for the
// feature tests in tests/feature.
//
// The tests never touch the dev database: they run against <dev db>_test on
// the same server (or TEST_DATABASE_URL), created and migrated once per run.
// They don't wrap each test in a rolled-back transaction, because the
// concurrency tests fire parallel requests that must race on real rows; every
// test makes its own throwaway players and apps instead.
package tests

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"app/accounts"
	"app/bootstrap"
	"app/economy"
	"app/ledger"
	"app/models"
	"app/registry"
	"app/support/random"
)

// HubURL is the hub's public URL in tests.
const HubURL = "http://hub.test"

// AdminEmail is in ADMIN_EMAILS in tests.
const AdminEmail = "admin@test.local"

var (
	prepared    sync.Once
	prepareErr  error
	databaseURL string
)

// DatabaseURL is TEST_DATABASE_URL, or DATABASE_URL with "_test" appended to its database name.
func DatabaseURL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		base = config.ReadEnv(config.Root()).String("DATABASE_URL", "postgres://pnxcore:pnxcore@localhost:5433/pnxcore")
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	u.Path = "/" + strings.TrimPrefix(u.Path, "/") + "_test"

	return u.String()
}

// createDatabase creates the test database when it doesn't exist yet.
func createDatabase(ctx context.Context, target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(u.Path, "/")
	admin := *u
	admin.Path = "/postgres"
	conn, err := pgx.Connect(ctx, admin.String())
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, `select exists(select 1 from pg_database where datname = $1)`, name).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = conn.Exec(ctx, `create database "`+strings.ReplaceAll(name, `"`, "")+`"`)

	return err
}

// Env is the test application's environment on top of .env.
func Env(extra map[string]string) laraveltest.Option {
	vars := map[string]string{
		"APP_ENV":                       "testing",
		"APP_DEBUG":                     "true",
		"DATABASE_URL":                  databaseURL,
		"DB_MAX_CONNECTIONS":            "30",
		"CORE_URL":                      HubURL,
		"BETTER_AUTH_URL":               HubURL,
		"BETTER_AUTH_SECRET":            "test-secret-test-secret-test-secret",
		"ADMIN_EMAILS":                  AdminEmail,
		"BOOTSTRAP_APPS":                "",
		"TRUSTED_ORIGINS":               "",
		"PNX_SIGNING_JWK":               "",
		"BETTER_AUTH_DISCORD_CLIENT_ID": "",
		"NUXT_PUBLIC_SENTRY_DSN":        "",
	}
	for k, v := range extra {
		vars[k] = v
	}

	return laraveltest.Env(vars)
}

// New boots the hub against the migrated test database. It skips the test
// when PostgreSQL can't be reached.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	prepared.Do(func() {
		databaseURL = DatabaseURL()
		if err := createDatabase(context.Background(), databaseURL); err != nil {
			prepareErr = fmt.Errorf("test database %s unavailable: %w", redact(databaseURL), err)

			return
		}
		client := laraveltest.New(t, bootstrap.Options(), Env(nil))
		res := client.Command("migrate --force")
		if res.Code != 0 {
			prepareErr = fmt.Errorf("migrating the test database failed: %v %s", res.Err, res.Stderr)
		}
	})
	if prepareErr != nil {
		if strings.Contains(prepareErr.Error(), "unavailable") && os.Getenv("CI") == "" {
			t.Skip(prepareErr)
		}
		t.Fatal(prepareErr)
	}

	return laraveltest.New(t, bootstrap.Options(), append([]laraveltest.Option{Env(nil)}, with...)...)
}

func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(invalid url)"
	}

	return u.Redacted()
}

// NoErr fails the test on err.
func NoErr(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Status is the HTTP status an error carries (0 for nil).
func Status(err error) int {
	if err == nil {
		return 0
	}

	return web.StatusOf(err)
}

// Message is the public message of an error ("" for nil).
func Message(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

// WantStatus fails unless err carries status (and, if given, message).
func WantStatus(t testing.TB, err error, status int, message ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a %d error, got none", status)
	}
	if got := Status(err); got != status {
		t.Fatalf("want status %d, got %d (%v)", status, got, err)
	}
	if len(message) > 0 && err.Error() != message[0] {
		t.Fatalf("want message %q, got %q", message[0], err.Error())
	}
}

// Equal fails unless got == want.
func Equal[T comparable](t testing.TB, got, want T, what ...string) {
	t.Helper()
	if got != want {
		label := ""
		if len(what) > 0 {
			label = what[0] + ": "
		}
		t.Fatalf("%sgot %v, want %v", label, got, want)
	}
}

// CreatePlayer makes a throwaway player with gems (through the ledger), claimed through yesterday.
func CreatePlayer(t testing.TB, ctx context.Context, gems int) string {
	t.Helper()
	id := "test_" + random.Alphanumeric(12)
	_, err := db.Exec(ctx, `insert into "user" (id, name, email, claimed_through, welcome_granted) values (?, 'Test', ?, ?, true)`,
		id, strings.ToLower(id)+"@test.local", economy.AddDays(economy.Day(time.Now()), -1))
	NoErr(t, err)
	if gems > 0 {
		_, err := ledger.Credit(ctx, id, gems, "admin", ledger.Options{})
		NoErr(t, err)
	}

	return id
}

// CreateUser makes a player with a name and email (and returns the row).
func CreateUser(t testing.TB, ctx context.Context, name, email string) models.User {
	t.Helper()

	user, err := accounts.CreateUser(ctx, accounts.NewUser{Name: name, Email: email})
	NoErr(t, err)

	return user
}

// CreateConnectedPlayer makes a player as if the hub had minted them a launch token for the app.
func CreateConnectedPlayer(t testing.TB, ctx context.Context, appID string, gems int) string {
	t.Helper()
	id := CreatePlayer(t, ctx, gems)
	NoErr(t, registry.RecordConnection(ctx, id, appID))

	return id
}

// AppOptions shape a test app.
type AppOptions struct {
	Unverified  bool
	Visibility  string
	OwnerUserID string
}

// TestApp is a throwaway app with one game whose slug is the app id.
type TestApp struct {
	AppID string
	Game  string
}

// CreateAppWithGame makes an app with one game declaring stars levels.
func CreateAppWithGame(t testing.TB, ctx context.Context, stars int, options ...AppOptions) TestApp {
	t.Helper()
	var o AppOptions
	if len(options) > 0 {
		o = options[0]
	}
	id := "t-" + strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}

		return 'x'
	}, strings.ToLower(random.Alphanumeric(9)))
	var owner *string
	if o.OwnerUserID != "" {
		owner = &o.OwnerUserID
	}
	_, err := db.Exec(ctx, `insert into apps (id, name, base_url, return_url_prefixes, api_key_hash, verified, owner_user_id)
		values (?, 'Test app', 'http://localhost:3999', ?::text[], ?, ?, ?)`,
		id, models.TextArray{"http://localhost:3999/"}, registry.HashKey(random.Token(32)), !o.Unverified, owner)
	NoErr(t, err)
	visibility := o.Visibility
	if visibility == "" {
		visibility = "public"
	}
	levels := make([]registry.ManifestStar, stars)
	for i := range levels {
		levels[i] = registry.ManifestStar{Key: fmt.Sprintf("s-%d", i+1), Name: fmt.Sprintf("Star %d", i+1)}
	}
	_, err = registry.ApplyManifest(ctx, id, registry.Manifest{Games: []registry.ManifestGame{{
		Slug: id, Name: "Test game", PlayPath: "/", Visibility: visibility, Stars: levels,
	}}})
	NoErr(t, err)

	return TestApp{AppID: id, Game: id}
}

// GemsOf is a player's balance.
func GemsOf(t testing.TB, ctx context.Context, userID string) int {
	t.Helper()

	gems, err := db.SelectOne[int](ctx, `select gems from "user" where id = ?`, userID)
	NoErr(t, err)

	return gems
}

// LedgerSum is the sum of a player's ledger rows: it must always equal their balance.
func LedgerSum(t testing.TB, ctx context.Context, userID string) int {
	t.Helper()

	sum, err := db.SelectOne[int](ctx, `select coalesce(sum(amount), 0)::int from gem_transactions where user_id = ?`, userID)
	NoErr(t, err)

	return sum
}

// Outcomes are the results of a burst.
type Outcomes[T any] struct {
	OK     []T
	Failed []error
}

// Burst runs n copies of fn at once and splits the outcomes.
func Burst[T any](n int, fn func(i int) (T, error)) Outcomes[T] {
	type result struct {
		v   T
		err error
	}
	results := make([]result, n)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := range n {
		done.Go(func() {
			start.Wait()
			v, err := fn(i)
			results[i] = result{v, err}
		})
	}
	start.Done()
	done.Wait()
	var out Outcomes[T]
	for _, r := range results {
		if r.err != nil {
			out.Failed = append(out.Failed, r.err)
		} else {
			out.OK = append(out.OK, r.v)
		}
	}

	return out
}

// AllStatus reports whether every error carries status.
func AllStatus(errs []error, status int) bool {
	for _, err := range errs {
		if Status(err) != status {
			return false
		}
	}

	return true
}
