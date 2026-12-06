# Polynux core

The hub of Polynux: accounts, the gem wallet, star levels, the leaderboard, the activity feed and the
registry of game apps. Any player can connect their own game through the developer API. Games run in their
own apps (first one: `polymarketcasino`) and connect through
[`docs/platform-contract.md`](docs/platform-contract.md).

Built with [Laravel for Go](https://go.laravel.com), Inertia v3 and Vue 3 (shadcn-vue, Tailwind v4).
Until December 2026 the hub was a Nuxt 4 app on Bun; the rewrite kept its database, URLs, sessions and API.

## Setup

Needs Go 1.27+, Node 24+ and Docker.

```sh
npm install
cp .env.example .env          # then set BETTER_AUTH_SECRET (openssl rand -base64 32)
docker compose up -d          # Postgres 17 on localhost:5433 (container pnxcore-postgres)
go run . migrate
go run . hub:seed             # casino app + admin dev@polynux.local / devdevdev
npm run dev                   # Go server (air, reloads on change) + Vite: http://localhost:3100
```

| | Port |
|---|---|
| Hub (this repo) | 3100 (`SERVER_PORT`) |
| Postgres (compose) | 5433, db/user/pass `pnxcore` |
| Casino app | 3200 (SQLite, no container) |

Ports 3000 and 5432 belong to the old site; leave them alone.

## Commands

| Command | What it does |
|---|---|
| `npm run dev` | Go server with live reload plus the Vite dev server |
| `npm run build` | Build the frontend into `public/build` |
| `go build -o app . && ./app` | Production binary (serves `public/build`) |
| `go test ./...` | Go tests. The feature tests create and migrate `pnxcore_test` on the compose Postgres (or `TEST_DATABASE_URL`) |
| `npm test` / `npm run types:check` | Frontend tests and vue-tsc |
| `go run . migrate` | Apply migrations |
| `go run . hub:seed` | Idempotent dev seed (refuses in production) |
| `go run . signing-key:rotate` | Rotate the launch-token key (the old key stays published 10 min). In production: `./app signing-key:rotate` in the container |
| `go run . list` | Every console command |

## Environment

The names are the ones the Nuxt hub read, so production's settings carry over unchanged.

| Variable | |
|---|---|
| `DATABASE_URL` | Postgres connection string |
| `BETTER_AUTH_SECRET` | Signs the session cookies (better-auth's format). `APP_KEY` is derived from it unless set |
| `BETTER_AUTH_URL` | Public hub URL (`http://localhost:3100`); Discord's redirect URI is `<BETTER_AUTH_URL>/api/auth/callback/discord` |
| `CORE_URL` | Public hub URL used as the launch token issuer and `APP_URL` (defaults to `BETTER_AUTH_URL`; production needs one of the two) |
| `SEED_CASINO_APP_KEY` | API key the seed gives the casino app (must equal the casino's `PNX_APP_KEY`) |
| `ADMIN_EMAILS` | Comma-separated emails that are admins regardless of role. Emails aren't verified: sign the admin up right after the first deploy |
| `TRUSTED_ORIGINS` | Optional extra origins for the auth API (comma-separated); their hosts are trusted as Host headers too |
| `TRUSTED_HOSTS` | Optional extra Host headers (comma-separated, `*.example.com` for subdomains). The image trusts `core.avmg.nl`; CORE_URL's and BETTER_AUTH_URL's hosts, `*.bitploy.nl` and localhost always are |
| `BETTER_AUTH_DISCORD_CLIENT_ID` / `_SECRET` | Optional. Discord login appears only when both are set |
| `PNX_SIGNING_JWK` | Optional ES256 private JWK (JSON). Otherwise a key pair is generated on first use and stored in `signing_keys` |
| `DATABASE_POOL_MAX` | Optional pool size |
| `BOOTSTRAP_APPS` | Optional JSON array of `{ id, name, baseUrl, returnUrlPrefixes?, key }`: apps created on start (verified, no owner), never overwritten. How the casino gets registered in production |
| `NUXT_PUBLIC_SENTRY_DSN` / `_ENVIRONMENT` / `_TRACES_SAMPLE_RATE` | Optional error reporting to Rustrak (server and browser) |
| `PORT` / `HOST` | Listen address (or `SERVER_PORT` / `SERVER_HOST`) |
| `TEST_DATABASE_URL` | Tests only; defaults to the `DATABASE_URL` database with `_test` appended |

## Connecting a game (any player, through the API)

1. Sign in, open `/settings/developer`, create a developer token (`pnxd_…`, shown once).
2. Give your coding agent the token and the brief from `/developers` (the same text is served at
   `/developers.md`; the API is described at `/api/v1/openapi.json`, and `/llms.txt` points at both).
3. The agent registers the app (`POST /api/v1/developer/apps` → app key), pushes the manifest, and tests the
   whole loop with `POST /api/v1/developer/apps/:id/test-launch`, no browser needed.
4. New apps are unverified: playable under "New", stars don't count yet, no bounties, spends capped at 10
   gems per player a day. An admin verifies an app on `/admin/apps` (or `POST /api/admin/apps/:id/verify`);
   earned bounties are then paid once.

The reference integration is `examples/hello-game/` (one Bun file, one HTML page). Run it against the local hub:

```sh
PNX_HUB_URL=http://localhost:3100 PNX_APP_ID=<app id> PNX_APP_KEY=pnx_… bun examples/hello-game/server.ts
```

Admins can also create apps on `/admin/apps` (owned by the admin, unverified until verified), rotate keys,
enable or disable apps, and create one-time password reset links for players.

## Docker

The `Dockerfile` builds the Vite assets and a static Go binary into an Alpine image that runs as a non-root
user. The container runs `./app migrate --force` and then serves on `0.0.0.0:3000`; the healthcheck calls
`/healthz`, which checks the database. Provide the environment variables above (`.env.example` lists the
production values). Never run the seed in production.

The first-party casino is registered through `BOOTSTRAP_APPS`: generate a key (`echo "pnx_$(openssl rand -hex 32)"`),
put it in the hub's `BOOTSTRAP_APPS` and in the casino's `PNX_APP_KEY`:

```sh
BOOTSTRAP_APPS='[{"id":"casino","name":"Polynux Casino","baseUrl":"https://casino.avmg.nl","key":"pnx_…"}]'
```

On start the hub creates the app, verified and without an owner (manage it on `/admin/apps`). Later starts
leave it untouched, so a key rotated on `/admin/apps` stays rotated (put the new key in the casino's
`PNX_APP_KEY`; the old one in `BOOTSTRAP_APPS` is then ignored). Invalid JSON or an invalid entry stops the
server.
