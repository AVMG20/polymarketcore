package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// drizzleMigrations is how many drizzle-kit migrations (drizzle/0000-0010 in
// the Nuxt hub) the schema below equals.
const drizzleMigrations = 11

// createHubTables is the baseline: the schema the Nuxt hub's drizzle
// migrations 0000-0010 built, with the same table, column, constraint and
// index names. Every statement is "if not exists", so on the production
// database, which already has all of it, the migration changes nothing; on an
// empty database it creates the whole schema. The drizzle schema and its
// __drizzle_migrations table are left alone.
//
// A database whose drizzle migrations stopped short of 0010 would keep its
// old columns under "if not exists", so the migration refuses to run on one.
func createHubTables(ctx context.Context) error {
	hasDrizzle, err := db.SelectOne[bool](ctx, `select to_regclass('drizzle.__drizzle_migrations') is not null`)
	if err != nil {
		return err
	}
	if hasDrizzle {
		applied, err := db.SelectOne[int](ctx, `select count(*)::int from drizzle.__drizzle_migrations`)
		if err != nil {
			return err
		}
		if applied < drizzleMigrations {
			return fmt.Errorf("the database has %d of the Nuxt hub's %d drizzle migrations: deploy the last Nuxt release first so drizzle-kit finishes them", applied, drizzleMigrations)
		}
	}

	_, err = db.Unprepared(ctx, hubSchema)

	return err
}

const hubSchema = `
CREATE TABLE IF NOT EXISTS "user" (
	"id" text PRIMARY KEY NOT NULL,
	"name" text NOT NULL,
	"email" text NOT NULL,
	"email_verified" boolean DEFAULT false NOT NULL,
	"image" text,
	"gems" integer DEFAULT 0 NOT NULL,
	"role" text DEFAULT 'player' NOT NULL,
	"claimed_through" date,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	"welcome_granted" boolean DEFAULT false NOT NULL,
	"emblem" text,
	"prestige" integer DEFAULT 0 NOT NULL,
	"game_order" text[],
	CONSTRAINT "user_email_unique" UNIQUE("email"),
	CONSTRAINT "user_gems_non_negative" CHECK ("gems" >= 0),
	CONSTRAINT "user_prestige_range" CHECK ("prestige" between 0 and 4)
);

CREATE TABLE IF NOT EXISTS "session" (
	"id" text PRIMARY KEY NOT NULL,
	"expires_at" timestamp with time zone NOT NULL,
	"token" text NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	"ip_address" text,
	"user_agent" text,
	"user_id" text NOT NULL,
	CONSTRAINT "session_token_unique" UNIQUE("token"),
	CONSTRAINT "session_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "session_user_id_idx" ON "session" USING btree ("user_id");

CREATE TABLE IF NOT EXISTS "account" (
	"id" text PRIMARY KEY NOT NULL,
	"account_id" text NOT NULL,
	"provider_id" text NOT NULL,
	"user_id" text NOT NULL,
	"access_token" text,
	"refresh_token" text,
	"id_token" text,
	"access_token_expires_at" timestamp with time zone,
	"refresh_token_expires_at" timestamp with time zone,
	"scope" text,
	"password" text,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "account_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "account_user_id_idx" ON "account" USING btree ("user_id");

CREATE TABLE IF NOT EXISTS "verification" (
	"id" text PRIMARY KEY NOT NULL,
	"identifier" text NOT NULL,
	"value" text NOT NULL,
	"expires_at" timestamp with time zone NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX IF NOT EXISTS "verification_identifier_idx" ON "verification" USING btree ("identifier");

CREATE TABLE IF NOT EXISTS "apps" (
	"id" text PRIMARY KEY NOT NULL,
	"name" text NOT NULL,
	"base_url" text NOT NULL,
	"return_url_prefixes" text[] DEFAULT '{}'::text[] NOT NULL,
	"api_key_hash" text NOT NULL,
	"status" text DEFAULT 'active' NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"owner_user_id" text,
	"verified" boolean DEFAULT false NOT NULL,
	"verified_at" timestamp with time zone,
	"last_seen_at" timestamp with time zone,
	"repo_url" text,
	"disabled_by_admin" boolean DEFAULT false NOT NULL,
	CONSTRAINT "apps_api_key_hash_unique" UNIQUE("api_key_hash"),
	CONSTRAINT "apps_owner_user_id_user_id_fk" FOREIGN KEY ("owner_user_id") REFERENCES "public"."user"("id") ON DELETE set null ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "apps_owner_user_id_idx" ON "apps" USING btree ("owner_user_id");

CREATE TABLE IF NOT EXISTS "developer_tokens" (
	"id" text PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL,
	"name" text NOT NULL,
	"token_hash" text NOT NULL,
	"token_prefix" text NOT NULL,
	"last_used_at" timestamp with time zone,
	"revoked_at" timestamp with time zone,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "developer_tokens_token_hash_unique" UNIQUE("token_hash"),
	CONSTRAINT "developer_tokens_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "developer_tokens_user_id_idx" ON "developer_tokens" USING btree ("user_id");

CREATE TABLE IF NOT EXISTS "app_connections" (
	"user_id" text NOT NULL,
	"app_id" text NOT NULL,
	"first_at" timestamp with time zone DEFAULT now() NOT NULL,
	"last_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "app_connections_user_id_app_id_pk" PRIMARY KEY("user_id","app_id"),
	CONSTRAINT "app_connections_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action,
	CONSTRAINT "app_connections_app_id_apps_id_fk" FOREIGN KEY ("app_id") REFERENCES "public"."apps"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "app_connections_app_id_idx" ON "app_connections" USING btree ("app_id");

CREATE TABLE IF NOT EXISTS "app_daily_spends" (
	"app_id" text NOT NULL,
	"user_id" text NOT NULL,
	"day" date NOT NULL,
	"spent" integer DEFAULT 0 NOT NULL,
	CONSTRAINT "app_daily_spends_app_id_user_id_day_pk" PRIMARY KEY("app_id","user_id","day"),
	CONSTRAINT "app_daily_spends_app_id_apps_id_fk" FOREIGN KEY ("app_id") REFERENCES "public"."apps"("id") ON DELETE cascade ON UPDATE no action,
	CONSTRAINT "app_daily_spends_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);

CREATE TABLE IF NOT EXISTS "games" (
	"slug" text PRIMARY KEY NOT NULL,
	"app_id" text NOT NULL,
	"name" text NOT NULL,
	"tagline" text,
	"description" text,
	"play_path" text DEFAULT '/' NOT NULL,
	"icon" text,
	"cover" text,
	"accent" text,
	"position" integer DEFAULT 0 NOT NULL,
	"retired_at" timestamp with time zone,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	"visibility" text DEFAULT 'draft' NOT NULL,
	CONSTRAINT "games_app_id_apps_id_fk" FOREIGN KEY ("app_id") REFERENCES "public"."apps"("id") ON DELETE restrict ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "games_app_id_idx" ON "games" USING btree ("app_id");

CREATE TABLE IF NOT EXISTS "game_stars" (
	"game" text NOT NULL,
	"key" text NOT NULL,
	"position" integer NOT NULL,
	"name" text NOT NULL,
	"description" text,
	"retired_at" timestamp with time zone,
	CONSTRAINT "game_stars_game_key_pk" PRIMARY KEY("game","key"),
	CONSTRAINT "game_stars_position_range" CHECK ("position" between 1 and 10),
	CONSTRAINT "game_stars_game_games_slug_fk" FOREIGN KEY ("game") REFERENCES "public"."games"("slug") ON DELETE restrict ON UPDATE no action
);

CREATE TABLE IF NOT EXISTS "player_stars" (
	"user_id" text NOT NULL,
	"game" text NOT NULL,
	"stars" integer DEFAULT 0 NOT NULL,
	"best_stars" integer DEFAULT 0 NOT NULL,
	"paid_best" integer DEFAULT 0 NOT NULL,
	"seq" bigint DEFAULT 0 NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "player_stars_user_id_game_pk" PRIMARY KEY("user_id","game"),
	CONSTRAINT "player_stars_range" CHECK ("stars" between 0 and 10 and "best_stars" between 0 and 10 and "paid_best" between 0 and 10),
	CONSTRAINT "player_stars_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action,
	CONSTRAINT "player_stars_game_games_slug_fk" FOREIGN KEY ("game") REFERENCES "public"."games"("slug") ON DELETE restrict ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "player_stars_game_idx" ON "player_stars" USING btree ("game");
CREATE INDEX IF NOT EXISTS "player_stars_unpaid_idx" ON "player_stars" USING btree ("game") WHERE "player_stars"."paid_best" < "player_stars"."best_stars";

CREATE TABLE IF NOT EXISTS "gem_transactions" (
	"id" text PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL,
	"amount" integer NOT NULL,
	"balance_after" integer NOT NULL,
	"category" text NOT NULL,
	"refund" boolean DEFAULT false NOT NULL,
	"app_id" text,
	"meta" jsonb,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "gem_transactions_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action,
	CONSTRAINT "gem_transactions_app_id_apps_id_fk" FOREIGN KEY ("app_id") REFERENCES "public"."apps"("id") ON DELETE set null ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "gem_transactions_user_created_idx" ON "gem_transactions" USING btree ("user_id","created_at");
CREATE INDEX IF NOT EXISTS "gem_transactions_created_idx" ON "gem_transactions" USING btree ("created_at");

CREATE TABLE IF NOT EXISTS "gem_spends" (
	"id" text PRIMARY KEY NOT NULL,
	"app_id" text NOT NULL,
	"idempotency_key" text NOT NULL,
	"user_id" text NOT NULL,
	"game" text NOT NULL,
	"amount" integer NOT NULL,
	"reason" text,
	"gems_after" integer DEFAULT 0 NOT NULL,
	"refunded_at" timestamp with time zone,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "gem_spends_app_id_apps_id_fk" FOREIGN KEY ("app_id") REFERENCES "public"."apps"("id") ON DELETE restrict ON UPDATE no action,
	CONSTRAINT "gem_spends_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE UNIQUE INDEX IF NOT EXISTS "gem_spends_app_key_uq" ON "gem_spends" USING btree ("app_id","idempotency_key");
CREATE INDEX IF NOT EXISTS "gem_spends_user_idx" ON "gem_spends" USING btree ("user_id");

CREATE TABLE IF NOT EXISTS "signing_keys" (
	"kid" text PRIMARY KEY NOT NULL,
	"private_jwk" jsonb NOT NULL,
	"public_jwk" jsonb NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"retired_at" timestamp with time zone
);

CREATE TABLE IF NOT EXISTS "emblem_history" (
	"id" text PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL,
	"emblem" text NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "emblem_history_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "emblem_history_user_created_idx" ON "emblem_history" USING btree ("user_id","created_at");

CREATE TABLE IF NOT EXISTS "activity_events" (
	"id" text PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL,
	"type" text NOT NULL,
	"payload" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "activity_events_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "activity_events_created_idx" ON "activity_events" USING btree ("created_at");
CREATE INDEX IF NOT EXISTS "activity_events_user_created_idx" ON "activity_events" USING btree ("user_id","created_at");

CREATE TABLE IF NOT EXISTS "play_sessions" (
	"id" text PRIMARY KEY NOT NULL,
	"game" text NOT NULL,
	"user_id" text NOT NULL,
	"started_at" timestamp with time zone NOT NULL,
	"ended_at" timestamp with time zone NOT NULL,
	"active_seconds" integer DEFAULT 0 NOT NULL,
	CONSTRAINT "play_sessions_user_id_user_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."user"("id") ON DELETE cascade ON UPDATE no action
);
CREATE INDEX IF NOT EXISTS "play_sessions_game_started_idx" ON "play_sessions" USING btree ("game","started_at");

CREATE TABLE IF NOT EXISTS "game_daily_peaks" (
	"game" text NOT NULL,
	"day" date NOT NULL,
	"peak" integer NOT NULL,
	CONSTRAINT "game_daily_peaks_game_day_pk" PRIMARY KEY("game","day")
);
`
