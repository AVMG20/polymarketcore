package feature_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/migrations"
	"app/support/random"
	"app/tests"
)

// throwawayDatabase creates an empty database next to the test database and
// drops it when the test ends. It returns its URL.
func throwawayDatabase(t *testing.T) string {
	t.Helper()
	tests.New(t) // skips when PostgreSQL is unavailable
	u, err := url.Parse(tests.DatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	name := "pnxcore_guardtest_" + strings.ToLower(random.Alphanumeric(8))
	admin := *u
	admin.Path = "/postgres"
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `create database "`+name+`"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `drop database if exists "`+name+`" with (force)`)
		conn.Close(context.Background())
	})
	u.Path = "/" + name

	return u.String()
}

func hubOn(t *testing.T, databaseURL string) *laraveltest.Client {
	t.Helper()

	return tests.New(t, laraveltest.Env(map[string]string{"DATABASE_URL": databaseURL}))
}

func drizzleHistory(t *testing.T, ctx context.Context, rows int) {
	t.Helper()
	_, err := db.Unprepared(ctx, `create schema if not exists drizzle;
		create table drizzle.__drizzle_migrations (id serial primary key, hash text not null, created_at bigint)`)
	tests.NoErr(t, err)
	for i := range rows {
		_, err := db.Exec(ctx, `insert into drizzle.__drizzle_migrations (hash, created_at) values (?, ?)`, random.Token(16), 1_760_000_000_000+i)
		tests.NoErr(t, err)
	}
}

// schemaFingerprint is every column, constraint and index of the public
// schema (bar Laravel's migrations table), plus the user rows.
func schemaFingerprint(t *testing.T, ctx context.Context) string {
	t.Helper()
	sum, err := db.SelectOne[string](ctx, `select md5(
		(select string_agg(table_name || '.' || column_name || ':' || data_type || ':' || is_nullable || ':' || coalesce(column_default, ''), ',' order by table_name, column_name)
			from information_schema.columns where table_schema = 'public' and table_name <> 'migrations')
		|| (select string_agg(conname || ':' || pg_get_constraintdef(oid), ',' order by conname)
			from pg_constraint where connamespace = 'public'::regnamespace and conrelid <> 'public.migrations'::regclass)
		|| (select string_agg(indexname || ':' || indexdef, ',' order by indexname)
			from pg_indexes where schemaname = 'public' and tablename <> 'migrations')
		|| (select coalesce(string_agg(id || ':' || email || ':' || gems, ',' order by id), '') from "user"))`)
	tests.NoErr(t, err)

	return sum
}

func TestTheBaselineRefusesADatabaseWhoseDrizzleMigrationsStoppedShort(t *testing.T) {
	hub := hubOn(t, throwawayDatabase(t))
	ctx := hub.Context()
	drizzleHistory(t, ctx, 5)

	res := hub.Command("migrate --force")
	if res.Code == 0 {
		t.Fatalf("migrate succeeded on a half-migrated drizzle database:\n%s%s", res.Stdout, res.Stderr)
	}
	if out := res.Stdout + res.Stderr + tests.Message(res.Err); !strings.Contains(out, "drizzle") {
		t.Fatalf("the refusal doesn't name drizzle: %s", out)
	}
	exists, err := db.SelectOne[bool](ctx, `select to_regclass('public."user"') is not null`)
	tests.NoErr(t, err)
	tests.Equal(t, exists, false, "user table created")
}

func TestTheBaselineChangesNothingOnAFullyMigratedDrizzleDatabase(t *testing.T) {
	hub := hubOn(t, throwawayDatabase(t))
	ctx := hub.Context()
	drizzleHistory(t, ctx, 11)
	// Build the full schema, then make the database look like production
	// before the cut-over: everything in place and no Laravel history.
	hub.Command("migrate --force").AssertSuccessful()
	_, err := db.Exec(ctx, `delete from migrations`)
	tests.NoErr(t, err)
	tests.CreatePlayer(t, ctx, 25)
	before := schemaFingerprint(t, ctx)

	hub.Command("migrate --force").AssertSuccessful()
	tests.Equal(t, schemaFingerprint(t, ctx), before, "schema and rows")
	ran, err := db.SelectOne[int](ctx, `select count(*)::int from migrations`)
	tests.NoErr(t, err)
	tests.Equal(t, ran, len(migrations.All), "recorded migrations")
	drizzleRows, err := db.SelectOne[int](ctx, `select count(*)::int from drizzle.__drizzle_migrations`)
	tests.NoErr(t, err)
	tests.Equal(t, drizzleRows, 11, "drizzle history")
}

func TestTheBaselineBuildsTheWholeSchemaOnAnEmptyDatabase(t *testing.T) {
	hub := hubOn(t, throwawayDatabase(t))
	ctx := hub.Context()
	hub.Command("migrate --force").AssertSuccessful()
	tables, err := db.SelectOne[int](ctx, `select count(*)::int from information_schema.tables
		where table_schema = 'public' and table_name in ('user', 'session', 'account', 'verification', 'apps', 'games', 'game_stars',
			'player_stars', 'gem_transactions', 'gem_spends', 'activity_events', 'play_sessions', 'game_daily_peaks', 'signing_keys',
			'developer_tokens', 'app_connections', 'app_daily_spends', 'emblem_history')`)
	tests.NoErr(t, err)
	tests.Equal(t, tables, 18, "hub tables")
}
