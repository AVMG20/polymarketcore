# Front-end handoff

The backend, auth, data layer and a minimal UI are in place. This file lists what to build on. Every
response type below is exported from `resources/js/shared/types/api.ts` (import from `#shared/types/api`); the economy
constants and title helpers are in `resources/js/shared/economy.ts`. Look and feel: `docs/design.md`. The app side of the
platform is in `docs/platform-contract.md`.

## Ground rules

- Toasts only for errors and failures (`toast.error` from `vue-sonner`). No success toasts.
- Every gem amount goes through `formatNumber(value, compact = true)` and shows in the gem chip; stars in the
  star chip. Numbers use the `tabular` utility (JetBrains Mono, tabular-nums).
- When a response carries the new balance, call `useMe().setGems(n)` instead of refetching.
- Keep page logic in composables; pages stay presentational.
- `npm run types:check` and `npm test` must pass (and `go test ./...` for server changes).

## The model in one paragraph

Players get 50 gems once and 10 a day into a claim pile that holds at most 100 ("x / 100 ready, full in N
days"). Each game gives each player a **star level from 0 to 10** that can go down; the player's total is the
sum of current levels in games that **count** (public, verified app, not retired). Titles follow the total and
can drop. Games of **unverified** apps are listed and playable only for their owner (and admins) until an admin verifies the app. **Drafts** are only
visible to their owner and admins. Games are public unless their manifest or maker says draft. `gameStatus()` (`#shared/game-status`) names where a game stands (live, in review, draft, off, retired); `PnxStatusPill` shows it. A game "might be offline" when its app hasn't called the hub for 24 h.

## Composables (`resources/js/composables/`, auto-imported)

Pages are Inertia pages (`resources/js/pages/`). Each gets its first paint as the `preload` prop, keyed like
`useResource`'s cache, then refreshes from the session API.

| Composable | Gives you |
|---|---|
| `useMe()` | `me: Ref<Me \| null>`, `loaded`, `loggedIn`, `isAdmin`, `refresh()`, `setGems(n)`, `patch(changes)`, `clear()`. Seeded from the `me` shared prop on every Inertia visit. |
| `useClaim()` | `claim()`, `pending`, `canClaim`, `claimableGems`, `pile` (`{ days, gems, cap, fullInDays }` for "x / 100 ready, full in N days"), `lastClaimed` (drive the gem-flight moment from it). Toasts on failure. |
| `useAuthActions()` | `signIn`, `signUp`, `signInWithDiscord`, `signOut`, `pending`, `error`, `redirectTarget` (honours `?redirect=`; `/connect` gets a full navigation). |
| `useHubConfig()` | `GET /api/config` → `{ discord }`. |
| `useProfile()` | `name`, `image` refs, `save()` (better-auth `updateUser`; the server validates), `pending`, `error`. |
| `useEmblem()` | The emblem editor: `current` (what the canvas starts from), `change(data)` (keeps an unsaved draft in this browser), `restoredDraft`, `dirty`, `reset()`, `history`, `load(entry)`, `save(data)`, `remove()` (back to image/initial), `busy`. Patches `me.emblem`. |
| `useDeveloperTokens()` | `tokens`, `max`, `create(name)`, `revoke(id)`, `revealed` (`{ token, secret }`: the secret is shown once), `busy`. |
| `useDeveloperGuide()` | `markdown` (the text of `/developers.md`), `copy()`, `copied`. |
| `usePnxBridge(iframeRef, appOrigin, { onStar, onRelaunch })` | The iframe postMessage bridge (contract §1), origin- and source-checked: `wallet` sets gems, `star { game, stars }` refetches `useMe` and sets `lastStar` (`{ game, stars, at }`), `title` sets `gameTitle`, `relaunch` calls `onRelaunch` at most once per 30 s. `sendHello()` on iframe `load`. |
| `useGameLaunch(slug)` | Client-only `GET /api/play/:slug/launch`: `launch` (`{ url, directUrl, app, game }`), `error`, `pending`, `reload()`. |
| `useGames()`, `useGame(slug)`, `useLeaderboard(limit, offset)`, `usePlayerProfile(id)`, `useFeed()`, `useGemStats(range)` | `useResource` wrappers over the read endpoints below (seeded from `preload`). |
| `useGemLedger(filter)` | The gem ledger for `{ range, dir, source }`: `items`, `total`, `hasMore`, `loadMore()` (continues with `before`). |
| `useGameSort(data)` | `/games` sorting, popular by default (the order the hub sends): `sort` (`?sort=`, remembered per browser), `options`, `games` (sorted), "My order" editing (`editing`, `toggleEditing`, `move(slug, toSlug)`, `reset()`; saves debounced to `PUT /api/me/game-order`). |
| `useAdminApps()` | `apps` (each with its `gameList`), `create`, `setStatus(id, status)`, `verify(id, publish)`, `revealedKey`, `busy`. |
| `useMyApps()`, `useMyApp(id)` | The player's apps with their games, or one app: `create`, `updateApp`, `rotateKey`, `updateGame`, `revealedKey`. Admins can open any app with `useMyApp`. |
| `useFeedbackList(slug, status)`, `useMyFeedback()`, `useNewFeedback(slug)`, `useFeedbackThread(slug, id)` | A game's open or closed feedback threads or the player's own (`threads`, `hasMore`, `more()`), opening one (`send`), and one thread (`reply`, `removeReply`, `close({ outcome?, note? })`, `reopen()`, `setMeToo(on)`, `remove`). |
| `useNotifications()` | The player's notifications: `unread` (live), `items`, `load()`, `more()`, `markRead({ through } \| { feedback })`, `latest` (the last one that came in while the page was open). |
| `useGameEditor(game)` | The form behind the game editor: `form`, `icon`, `changes` (only what differs), `dirty`, `reset()`. |
| `useAwaitingReview()` | How many apps wait for an admin (the `awaitingReview` shared prop, admins only). |

Utils (`resources/js/utils/`, auto-imported): `apiFetch<T>(url, opts)`, `apiErrorMessage(e, fallback)`,
`apiErrorStatus(e)`, `formatNumber(value, compact)`, `timeAgo(iso)`, `safeRedirect(raw)`, `authClient`.
Page guards are server-side route middleware (`access.Players`, `access.Guests`, `access.Admins` in `routes/web.go`).

## Session API (cookie auth)

All errors are `{ statusCode, statusMessage }`. Dates are ISO strings. Every player in a response (`PlayerRef`: top
players, leaderboard entries, profiles, feed events) is `{ id, name, image, emblem, prestige }`; pass all of
them to `PnxPlayerAvatar`. App owners in `AppInfo` stay `{ id, name, image }` (it is part of `/api/v1`); the
game's maker is `GameSummary.app.owner` (a full `PlayerRef`).

| Route | Auth | Response |
|---|---|---|
| `GET /api/me` | user (401 signed out) | `Me`: `{ id, name, email, image, emblem, prestige, gems, stars (counted total), title, nextTitle, claimable: { days, gems, cap, fullInDays }, role, createdAt }`. Also retries a failed welcome grant. |
| `PUT /api/me/emblem` | user | `{ emblem }` (EmblemData or its JSON; `null` clears) → `{ emblem, historyId }`. 400 `emblem is not a valid emblem`. History keeps the newest `EMBLEM_HISTORY_LIMIT`. |
| `GET /api/me/emblem/history` | user | `{ entries: [{ id, emblem, createdAt }] }`, newest first |
| `PUT /api/me/game-order` | user | `{ order: [slug, …] }` (deduped, at most `GAME_ORDER_MAX`, games the viewer can see; `[]` clears) → `{ order }`. 400 `order: unknown game <slug>`. |
| `POST /api/gems/claim` | user, 5 per 10 s | `{ gems, claimed, days }` |
| `GET /api/gems/history?page&pageSize&range&dir&kind&game&before` | user | `{ items: [{ id, kind: 'welcome'\|'daily'\|'admin'\|'spend'\|'refund'\|'bounty', game, gameName, amount (signed), balanceAfter, category, refund, appId, meta, createdAt }], page, pageSize, total }`. Filters: `range` (`7d`/`30d`/`90d`/`all`), `dir` (`in`/`out`), `kind`, `game` (slug); `before=<id>` loads the rows after that one. |
| `GET /api/gems/stats?range=30d` | user | `{ range, from, to, bucket: 'day'\|'week', balance, startBalance, totals: { in, out, net, moves }, buckets: [{ day, in, out, net, moves, balance }], sources: [{ kind, direction, game, gameName, amount, moves }] }`. Europe/Amsterdam days; an all-time range over 120 days is bucketed by week. |
| `GET /api/showcase` | public | `{ games: [{ slug, name, tagline, icon, cover, video, accent }] }` (verified public games for the signed-out landing page, no usernames or stats). |
| `GET /api/games` | user | `{ games: GameSummary[], order: string[] \| null (the viewer's own order) }`, verified apps first, each most popular first (`readmodel/popularity.go`). `GameSummary`: `{ slug, name, tagline, description (markdown), playPath, icon (url or `lucide:name`), cover, video, accent, position, visibility, counts, offline, app: { id, name, origin, verified, repoUrl, owner: PlayerRef \| null }, stars: StarLevel[], maxStars, me: { stars, best } \| null, createdAt, players (holding a star), playSeconds and weekPlayers (last 7 days), hot, playedAt (when the viewer last played) }`. `StarLevel`: `{ key, position (level), name, description, bounty, holders (players at ≥ this level) }`. `groupGameSections` splits it into the listed games and the viewer's own unlisted ones; other makers' unlisted games (admins get them) are left to `/admin/apps`. |
| `GET /api/games/:slug` | user | `{ game, topPlayers: [{ id, name, image, stars, best }], recent: FeedEvent[] }` |
| `GET /api/games/:slug/feedback?status=open\|closed&before=<id>` | user | `{ game, threads: [{ id, kind: 'bug'\|'idea'\|'other', title, open, outcome: 'resolved'\|'declined'\|null, game, author, replies, meToos, createdAt }] (30, newest first), open, closed (counts), more }` |
| `GET /api/me/feedback?before=<id>` | user | `{ threads, more }`: what the player sent in, on every game |
| `POST /api/games/:slug/feedback` | user, 5 per 10 min | `{ kind, title, body? }` → the thread (201) |
| `GET /api/games/:slug/feedback/:id` | user | `{ game, kind, title, open, closing: { outcome, note, by, at } \| null, canClose, canResolve, meToos, meToo, canMeToo, post, replies }`; `post` and each reply are `{ id, body (markdown), author, maker, canDelete, createdAt }` |
| `PATCH /api/games/:slug/feedback/:id`, `DELETE` | author, maker (PATCH only), admin | `{ open: true }` or `{ open: false, outcome?, note? }` (outcome: maker and admins) → the thread; `{ deleted: true }` |
| `PUT /api/games/:slug/feedback/:id/me-too`, `DELETE` | user | On an open bug of someone else → the thread |
| `POST /api/games/:slug/feedback/:id/replies`, `DELETE …/replies/:reply` | user, 10 per minute; author, admin | `{ body }` → the thread (201); the thread |
| `GET /api/me/notifications?before=<id>` | user | `{ notifications: [{ id, kind: 'feedback'\|'reply'\|'closed'\|'resolved'\|'declined'\|'reopened'\|'broken', read, actor, feedbackId, feedbackKind, title, mine, note, game, createdAt }] (30, newest first), unread, more }` |
| `POST /api/me/notifications/read` | user | `{ through: <id> }` (that one and older) or `{ feedback: <thread id> }` → `{ unread }` |
| `GET /api/leaderboard?limit&offset` | user | `{ entries: [{ rank, id, name, image, stars, title, heldSince, games: { [slug]: level }, madeGames: [{ slug, name, icon, accent }] }], total, me }`. Ties go to whoever has held their total longest. |
| `GET /api/players/:id` | user | `{ player: { id, name, image, stars, title, nextTitle, rank, joinedAt }, tracks: StarTrack[], games: GameSummary[] (games of apps the player owns), recent: FeedEvent[] }`. `StarTrack`: `{ game, name, icon, accent, counts, verified, retired, stars, best, maxStars, updatedAt, levels: [{ key, position, name, description }] }` (public games the player has a level in). |
| `GET /api/feed?before=<iso>` | user | `{ events: [{ id, type: 'star'\|'claim'\|'join'\|'title', player, payload, createdAt }] }` (50). Star payload: `{ game, gameName, from, stars, direction: 'up'\|'down', name, total }` → "reached ★3" / "dropped to ★1". |
| `GET /api/play/:slug/launch` | user | `{ url (iframe src with #pnx), directUrl (/connect path for "open in new tab"), app: { id, origin }, game: { slug, name } }`. Never cache it. |
| `GET /api/config` | public | `{ discord }` |
| `GET/POST /api/developer/tokens`, `DELETE /api/developer/tokens/:id` | user | `{ tokens, max }` / `{ token, secret }` / `{ revoked: true }` |
| `GET /api/me/apps`, `GET /api/me/apps/:id` | user (admins: any app by id) | `{ apps: AppWithGames[] }`, `{ app, games: OwnedGame[] }` |
| `GET /api/admin/apps` | admin | `{ apps: AppWithGames[] }`, an `AppInfo` plus `gameList: OwnedGame[]`: `{ id, name, baseUrl, returnUrlPrefixes, repoUrl, status, verified, verifiedAt, owner, createdAt, games, lastSeenAt }` |
| `POST /api/admin/apps` | admin | `{ id, name, baseUrl, returnUrlPrefixes?, repoUrl? }` → `{ app, apiKey }` |
| `POST /api/admin/apps/:id/rotate-key` | admin | `{ app, apiKey }` |
| `PATCH /api/admin/apps/:id` | admin | `{ name?, baseUrl?, returnUrlPrefixes?, repoUrl? (null clears), status? }` → `{ app }` |
| `POST /api/admin/apps/:id/verify` | admin | `{ publish?: true }` (also makes its drafts public) → `{ app, paid: { players, gems } }` |
| `POST /api/admin/password-reset` | admin | `{ email }` → `{ url, expiresInMinutes }` (one-time link to `/reset-password`) |
| `/api/auth/**` | | better-auth's endpoints, served by the Go hub (use `authClient`) |

Outside `/api`: `/connect`, `/.well-known/jwks.json`, `/healthz`, `/developers.md`, `/llms.txt`,
`/developers/hello-game/<file>`, and the machine API under `/api/v1` (see `/api/v1/openapi.json`).

## Components

- shadcn-vue in `resources/js/components/ui`, auto-registered without prefix (`<Button>`, `<Card>`, …): button
  (extra variants `chunky` and `gem` with the press shadow), card, input, label, dialog, dropdown-menu,
  avatar, badge, tooltip, tabs, table, skeleton, sonner, separator, sheet, scroll-area, slider, progress. Add more with
  `npx shadcn-vue@latest add <name>` (`components.json` points it at `resources/js/components/ui`); replace
  `"@lucide/vue"` with `"lucide-vue-next"` if it adds that import.
- `resources/js/components/pnx/` (used as `<PnxGemChip>` etc.), deliberately plain: `GemGlyph`, `StarGlyph`,
  `GemChip` (`amount`, `compact`), `StarChip` (`count`), `PlayerAvatar` (`name`, `image`, `emblem`, `prestige`:
  the one avatar; emblem, else image, else initial, with the rotating tier ring when `prestige > 0`),
  `PrestigeBadge` (`prestige`, `size`: the roman numeral next to a name, tier name in a tooltip),
  `EmblemSvg` (`data`), `EmblemEditor` (`v-model`, `busy`, `@save`), `StarTrack` (`levels`, `stars`, `best`: filled up to
  the current level, outlined up to the best, names in tooltips), `AppHeader`.
- Tailwind tokens: `bg-gem`, `text-gem`, `bg-star`, `text-star`, `text-star-foreground`, `bg-coin`,
  `bg-success`, plus the shadcn set; fonts `font-display`, `font-sans`, `font-mono`; utility `tabular`.
- Layouts: `DefaultLayout` (header + centred main, the default), `BareLayout` (full screen, used by `/play/:slug` through `defineOptions({ layout: BareLayout })`).

## Pages

`/login`, `/register`, `/reset-password`, `/` (claim pile and title, jump back in,
popular games, feed; signed out: the landing page with every game), `/games/[slug]/feedback` (a game's threads) and `/games/[slug]/feedback/[id]`, `/feedback` (what the player sent in), `/leaderboard`, `/play/[slug]` (sandboxed iframe shell with a slim top bar, the
bridge, relaunch and "open in new tab"), `/settings` (name and avatar), `/settings/emblem` (emblem editor and saved history), `/settings/developer` (My games:
add one with an agent prompt or by hand, publish, tokens), `/settings/developer/apps/[id]` (steps until it is live, games,
settings, key), `/settings/developer/apps/[id]/games/[slug]` (the game editor), `/developers` (what to know, the agent guide), `/gems` (range
tiles, in/out/net and balance chart, sources, filtered ledger), `/admin/apps` (the review queue, then every app).
