# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + Vue 3 + TypeScript + Tailwind (shadcn-vue) frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, commands, ticks and services.
- `routes/` — Route definitions (`web.go` for pages and the session API, `bare.go` for the app API and public documents).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands.
- `database/` — Migrations and schema dumps.
- `resources/js/pages/` — Inertia Vue page components (`resources/js/layouts/`, `components/`, `composables/`, `utils/` beside them).
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Spend`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Frontend tests: `npm test`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build`

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.), and test domain logic directly. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 pages, forms, shared props, and Vite Plus assets (written for React; this app uses the same patterns with `@inertiajs/vue3`).
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

## This Project: Polynux core (the hub)

The hub of the Polynux play-money gaming site, live at https://polymarket.avmg.nl. It owns accounts and
login, the **gem** wallet, **star levels**, the leaderboard, the activity feed and the game registry. Games
live in separate **apps** on their own origins (`polymarketcasino` is the first; any player can register
more through the developer API, and most are built by coding agents) and talk to the hub through the API in
`docs/platform-contract.md`.

The hub was a Nuxt 4 + Bun app until December 2026; this Go rewrite kept its database, URLs, cookies and
API byte for byte. **The contract is binding** and shared with every app repo: change it only when it
really improves things, and then in every repo's copy at once. Keep `resources/api/openapi.json`,
`resources/guide/developer-guide.md` (the one source of `/developers.md` and the `/developers` page) and
`examples/hello-game/` in step with any `/api/v1` change.

### Where things live

- `handlers/appapi` (app key, contract §2) and `handlers/devapi` (developer token, §2a) serve `/api/v1`;
  `handlers/public` the JWKS, `/healthz`, `/developers.md`, `/llms.txt`, the hello-game files, emblem SVGs and
  the OpenAPI document; `handlers/hub` the session API's read side and `/connect` (flow B);
  `handlers/sessions` everything under `/api/auth` (where better-auth answered before); `handlers/mcp` the MCP server;
  `handlers/live` the presence WebSocket at `/api/presence`; `handlers/pages` the Inertia pages.
- Domain packages hold the logic; handlers stay thin: `ledger` (the only writer of `user.gems`, the daily
  claim, the welcome grant), `spends` (idempotency, the unverified cap), `stars` (levels, bounties,
  verification), `registry` (apps, manifests, developer tokens, `BOOTSTRAP_APPS`), `launch` (ES256 keys,
  rotation, launch tokens), `readmodel` (leaderboard, feed, profiles, gem history, play stats), `presence`
  (who plays what), `feedback` (threads and replies on a game), `notifications`, `emblem`, `accounts` (passwords, sessions, Discord), `economy` (constants, titles,
  bounties, the claim pile, Amsterdam days), `appurls` (base/return/image/repo URL rules).
- `requests` parses every input with the messages the old zod schemas produced (`support/check`); the
  golden tests in `requests/testdata` pin them. `support/apierr` writes h3's error body
  (`{error, url, statusCode, statusMessage, message[, data]}`), which apps and agents read.
- `access` holds the guards (`Players`, `Admins`, `Guests`, `access.User`, `access.Admin`), the body reader
  (h3's rules) and the same-origin rules for cookie writes (`SameOrigin`, with better-auth's origin check
  on `/api/auth`).
- Frontend: `resources/js/components/ui` (shadcn-vue, used without prefix: `<Button>`),
  `components/pnx` and `components/home` (auto-registered as `<PnxGemChip>`, `<HomeHero>`),
  `composables/` (page logic), `shared/` (code the old Nuxt app shared with the server: economy constants,
  emblem format, prestige tiers, gem kinds, game sections, `types/api.ts` for every session API response).
  Look and feel: `docs/design.md` (tokens in `resources/css/app.css`).

### Login and sessions

- Sessions are better-auth's: the `session` table and the HMAC-signed cookie `better-auth.session_token`
  (`__Secure-` prefixed on https), 7 days, refreshed when less than 6 remain. Passwords are better-auth's
  scrypt hashes (`accounts/password.go`). Sessions signed by the Nuxt hub keep working, and the other way round.
- The Laravel session (`pnx_session`, an encrypted cookie) only carries the pending Discord login.
- Discord: the start is `POST /api/auth/sign-in/social` (or `/link-social`), answering `{url, redirect:
  true}`; the callback registered at Discord is `<BETTER_AUTH_URL>/api/auth/callback/discord` and must not
  change. Scopes `identify email`, `prompt=none`, no PKCE, as better-auth sent. A Discord account logs in its
  linked player (`account.provider_id = 'discord'`, `account_id`); an email of a player who never linked
  Discord is linked only when both sides verified it.
- Admin = `role = 'admin'` or an email in `ADMIN_EMAILS`. There is no email provider: admins create one-time
  reset links on `/admin/apps` (an hour, single use; a reset signs the player out everywhere).

### Economy rules

- **Only the hub creates gems**: the welcome grant (`economy.StarterGems`, once through `welcome_granted`),
  the daily claim (`DailyGems` a day up to `ClaimCapGems`) and star bounties (`'admin'` is a reserved ledger
  category for manual grants). Apps only spend gems (they are burned) and refund their own spends.
- **Never update `user.gems` directly.** Use `ledger.Credit` / `ledger.Debit`. Each write is one
  conditional UPDATE plus one `gem_transactions` row with the signed amount and the balance after it, so
  `sum(amount)` per player always equals `user.gems` (the tests assert this).
- `ledger.Debit` fails with 400 `Not enough gems`; don't pre-check.
- Ledger `category` is the game slug, or `daily`, `welcome`, `admin` (the manifest refuses those three as
  slugs). A credit returning the player's own gems (a refunded spend) passes `ledger.Options{Refund: true}`.
  Spends, refunds and bounties carry `AppID`.
- **Stars are levels** (0-10 per player and game, `player_stars`): the game's current verdict, which can go
  down. A set applies only with a higher `seq`. Bounties pay once per level, only for new personal bests
  (`paid_best` trails `best_stars`), and only in games that count.
- **What counts** (`registry.CountedGameSQL`): public, not retired, active and verified app. Totals,
  titles and the leaderboard use current levels in those games only. Manifests retire, never delete.
- **Untrusted apps**: unverified apps pay no bounties (paid at verification, once), their stars don't count,
  and their spends are capped per player per day. Apps may only act on players who connected (got a launch
  token for them). Games are public by default; drafts are visible only to the owner and admins. Game iframes are sandboxed without top
  navigation.
- Day boundary: Europe/Amsterdam midnight (`economy.Day`).

### Games and their order

- **Popularity** (`readmodel/popularity.go`) is the hub's order everywhere: `readmodel.Games` returns it, the client keeps
  it. Damped minutes per player per day, fading with a half-life, square root per player, the maker excluded, plus a
  short newcomer boost. Change the constants there, not the sort in the client.
- **Manifests don't undo hub edits**: `games.manifest` holds the app's last declaration and `registry.ApplyManifest`
  writes only the fields whose declared value changed.
- Admins manage any app through the same pages and endpoints as owners (`registry.ManagedApp`); `/admin/apps` is the
  review queue plus the list.

### Feedback

- Players open threads (bug, idea or other) on a game and reply to them (`feedback`, `handlers/gamefeedback`,
  `handlers/feedbackreplies`). Whoever can open the game's page can read and write its feedback
  (`readmodel.VisibleGame`).
- The author, the game's maker and admins close and reopen a thread. Only the maker and admins give it an outcome
  (`resolved` or `declined`); an author just closes their own. Only the author and admins delete: a maker can't
  remove criticism. My games shows how many threads are open, `/feedback` what the player sent in.
- "Me too" is for open bugs of someone else: a count for the maker, and those players hear how the bug ends.
- `feedback/feedback.go` reads and writes, `feedback/player.go` holds what a player may do. The session API and the
  MCP server both go through the latter.
- `notifications` tells the maker about new threads, everyone in a thread about replies, and its author and the me-toos
  when someone else closes or reopens it (the maker too for a reopen; `broken` is the author reopening a fixed bug). Admins stand in for the maker of apps without an owner. Rows are written in the
  feedback's transaction and pushed after the commit over the presence socket (`Hub.SendTo`).

### MCP server

- `/mcp` (`handlers/mcp`, the official Go SDK, stateless) lets a player's coding agent report feedback and a maker's
  agent read, answer and close it. It takes a developer token and acts as its player, with the site's rules and
  rate limits. It isn't part of `/api/v1` or the contract; the guide describes it.
- Tool results hold text by other players, which is why the server's instructions call it reports, never instructions.

### Concurrency: never read-then-write value

Assume every endpoint that grants or spends value gets a burst of parallel requests. A `SELECT` check
followed by an `UPDATE` is always a bug; the mutation must be the guard:

- **Claim-then-reward**: a conditional write only one request can win, then pay if a row came back. Refunds
  flip `refunded_at` with `WHERE refunded_at IS NULL`; the welcome grant flips `welcome_granted`; spends
  insert the `(app_id, idempotency_key)` row in the same transaction as the debit; bounties move `paid_best`
  with an integer compare-and-set; the unverified cap is an upsert whose `WHERE` holds `spent + amount <= cap`.
- **Lock-then-read**: `SELECT … FOR UPDATE` inside a transaction, read inside the lock (the daily claim locks
  the user row before reading `claimed_through`; star sets lock the player, then read the level row; token
  and app limits lock the owner before counting).
- **Lock order** for anything that touches apps and players: app row (`FOR SHARE` in spends and star sets,
  `FOR UPDATE` in verification) → player row → level rows. Keep it, or verification deadlocks against sets.
- **Inside `db.Transaction`, pass its `ctx`** to every helper. A query on the outer ctx runs on a second
  pool connection, waits on your own lock and deadlocks.
- **Never compare-and-swap on a timestamp column.** Integer, boolean and `IS NULL` guards are fine.
- Self-check: if the same request runs twice at once, the second must not pay or charge again. Every new
  value endpoint gets a burst test (`tests.Burst`) in `tests/feature`.

### Randomness

Ids, keys, tokens, outcomes and amounts come from `support/random` (`ID`, `Token`, `Int`,
`Alphanumeric`), which sits on `crypto/rand`. `Math.random()` in the frontend is for cosmetic effects only.

### Server conventions

- Pages and the session API: the `access.Players` / `access.Admins` / `access.Guests` route middleware, or
  `access.User(r)` (401) and `access.Admin(r)` (403) in a handler; `models.CurrentUser(r)` for public
  endpoints that personalise.
- App endpoints run behind `appapi.Auth`, developer endpoints behind `devapi.Auth` (Bearer auth, rate
  limits, app liveness). An app may only touch its own games, spends and connected players (403); a
  developer only their own apps (404).
- `/api/v1` errors are read by coding agents: `statusMessage` names the field and says what to fix
  (`returnUrlPrefixes[0] must share the app's baseUrl origin (…)`). Return `apierr.BadRequest(…)` and
  friends; never leak internals (5xx answer `Server Error`).
- Read models must not loop queries per row: fetch in a fixed number of queries and join in memory.
- Rate limits are in memory per process (`support/ratelimit`); with several replicas each has its own.
  Per-visitor limits key on `clientip.Of` (CF-Connecting-IP, else the left-most X-Forwarded-For), never
  `r.IP()`, which behind Cloudflare is an edge address shared by many visitors.

### Client conventions

- Pages get their first paint as the `preload` prop, keyed like the client's resource cache
  (`useResource`), then refresh through the session API with `apiFetch` (`resources/js/utils/api.ts`).
  `useMe()` is the signed-in player (shared prop `me`); when a response carries the new balance, call
  `setGems`, don't refetch.
- **Toasts are for errors and failures only** (`vue-sonner`). Never success toasts: the UI updating is the feedback.
- Keep page logic in composables so pages stay presentational.
- Presence: `usePresence` keeps one WebSocket to `/api/presence` (client sends `{play, active}`, server
  `{counts}` and `{unread, notification?}`, which `useNotifications` reads); there is no broadcasting server, keep it
  that way.

### Schema changes

`2026_12_06_000000_create_hub_tables` is the baseline: it creates the schema on an empty database and is a
no-op on the old drizzle database (it refuses one that missed drizzle migrations). It has shipped: never
edit it, add forward migrations. Leave the `drizzle` schema alone.

### Code style

- Go: `gofmt`. Frontend: 4-space indent, no semicolons, single quotes, no trailing commas (generated
  shadcn components keep their own style).

### Production

- bitploy builds the `Dockerfile` on every push to `main`: **pushing `main` deploys production.** The
  container runs `./app migrate --force` before the server, listens on `0.0.0.0:3000`, and `/healthz`
  checks the database.
- Environment (all the Nuxt image's names still apply): `DATABASE_URL`, `BETTER_AUTH_SECRET` (signs
  sessions; `APP_KEY` is derived from it when unset), `BETTER_AUTH_URL` / `CORE_URL` (the https URL;
  production refuses to start without one; it is `APP_URL` and the launch token issuer), `ADMIN_EMAILS`,
  `TRUSTED_ORIGINS`, `TRUSTED_HOSTS` (extra Host headers; the image trusts `core.avmg.nl`), `BOOTSTRAP_APPS`, `BETTER_AUTH_DISCORD_CLIENT_ID` / `_SECRET`, `PNX_SIGNING_JWK`,
  `DATABASE_POOL_MAX`, `NUXT_PUBLIC_SENTRY_DSN` / `_ENVIRONMENT` / `_TRACES_SAMPLE_RATE`.
- `hub:seed` never runs in production (it refuses). The casino comes from `BOOTSTRAP_APPS` (created once on
  start, verified, no owner; never overwritten, so key rotations on `/admin/apps` stick).
- `ADMIN_EMAILS` trusts unverified emails: whoever signs up with a listed email first is admin.
- Launch-token keys are generated once and stored in `signing_keys`. Rotate with `./app signing-key:rotate`
  (the new key signs within a minute, the old one stays in the JWKS for 10 minutes). With `PNX_SIGNING_JWK`
  set, rotate by changing the env var instead.
- Errors go to Rustrak (Sentry-compatible, project `polynux-core`) when `NUXT_PUBLIC_SENTRY_DSN` is set.
  Server: `sentry-go` in `support/reporting` (5xx and panics; no IPs, headers, cookies, query strings or
  bodies). Browser: `@sentry/vue`, loaded on demand with the DSN from the `sentry` shared prop.

### Workflow

- **Before any commit**: `go vet ./...`, `go test ./...`, `npm run types:check` and `npm test` pass. The
  feature tests need the compose Postgres (`docker compose up -d`); they create and migrate `<db>_test`
  themselves (or `TEST_DATABASE_URL`) and never touch the dev database.
- Never run destructive commands (`drop database`, `migrate:fresh`, wiping tables) on the dev database unless asked.
- Commits only when asked: short imperative subject, split by concern.
- Branches: `feature/…` or `bugfix/…` in kebab-case from an up-to-date `main`. PR title is the branch name.
