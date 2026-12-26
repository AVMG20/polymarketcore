import type { Ref } from 'vue'
import { toast } from 'vue-sonner'
import type { GameOrderResponse, GamesResponse, GameSummary } from '#shared/types/api'

export type GameSort = 'popular' | 'newest' | 'stars' | 'mine'

// The old key remembered a choice from before popular became the default.
const STORAGE_KEY = 'pnx-games-order'
const SAVE_DELAY_MS = 600

function readStored(): string | null {
    try {
        return localStorage.getItem(STORAGE_KEY)
    } catch {
        return null
    }
}

function store(sort: GameSort) {
    try {
        localStorage.setItem(STORAGE_KEY, sort)
    } catch {
        // private mode or blocked storage: the URL still carries the choice
    }
}

/** `games` in `order` first (by their place there), the rest after in their incoming (hub) order. */
export function applyOrder(games: GameSummary[], order: readonly string[]): GameSummary[] {
    const rank = new Map(order.map((slug, i) => [slug, i]))
    return games
        .map((game, i) => ({ game, i, r: rank.get(game.slug) ?? Number.POSITIVE_INFINITY }))
        .sort((a, b) => a.r - b.r || a.i - b.i)
        .map(x => x.game)
}

/** The games sorted by `sort`; ties keep the hub order (the incoming order), which is by popularity. */
export function sortGames(games: GameSummary[], sort: GameSort, order: readonly string[]): GameSummary[] {
    if (sort === 'popular') return games
    if (sort === 'mine') return applyOrder(games, order)
    const by: Record<'newest' | 'stars', (a: GameSummary, b: GameSummary) => number> = {
        newest: (a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt),
        stars: (a, b) => (b.me?.stars ?? 0) - (a.me?.stars ?? 0) || b.maxStars - a.maxStars
    }
    return games.map((game, i) => ({ game, i })).sort((a, b) => by[sort](a.game, b.game) || a.i - b.i).map(x => x.game)
}

/**
 * Sorting of the games list, most popular first unless the player picks
 * another: the choice lives in `?sort=` and is remembered per browser. Signed-in players also get "My order", which they set by
 * moving cards while `editing`; it saves (debounced) to `PUT /api/me/game-order`.
 */
export function useGameSort(data: Ref<GamesResponse | null | undefined>) {
    const query = useQuery()
    const { loggedIn } = useMe()

    const options = computed<GameSort[]>(() => (loggedIn.value ? ['popular', 'newest', 'stars', 'mine'] : ['popular', 'newest']))
    const fallback: GameSort = 'popular'
    const valid = (v: unknown): GameSort | null => (typeof v === 'string' && options.value.includes(v as GameSort) ? v as GameSort : null)

    const sort = computed<GameSort>({
        get: () => valid(query.get('sort')) ?? fallback,
        set: (value) => {
            store(value)
            query.set({ sort: value === fallback ? undefined : value })
        }
    })

    onMounted(() => {
        if (query.get('sort')) return
        const stored = valid(readStored())
        if (stored && stored !== fallback) query.set({ sort: stored })
    })

    // Unsaved moves live in `local` and win over the saved order until the save lands.
    const local = ref<string[] | null>(null)
    const editing = ref(false)
    const dirty = ref(false)
    const order = computed(() => local.value ?? data.value?.order ?? [])

    const games = computed(() => sortGames(data.value?.games ?? [], sort.value, order.value))

    let timer: ReturnType<typeof setTimeout> | undefined
    async function save() {
        clearTimeout(timer)
        if (!dirty.value) return
        dirty.value = false
        try {
            const res = await apiFetch<GameOrderResponse>('/api/me/game-order', { method: 'PUT', body: { order: order.value } })
            if (data.value) data.value = { ...data.value, order: res.order.length ? res.order : null }
            if (!dirty.value) local.value = null
        } catch (e) {
            toast.error(apiErrorMessage(e, "Couldn't save your order"))
        }
    }
    function queueSave() {
        dirty.value = true
        clearTimeout(timer)
        timer = setTimeout(save, SAVE_DELAY_MS)
    }

    /** Move `slug` to the place of `to` (array-move semantics), in the displayed order. */
    function move(slug: string, to: string) {
        const list = games.value.map(g => g.slug)
        const from = list.indexOf(slug)
        const at = list.indexOf(to)
        if (from < 0 || at < 0 || from === at) return
        list.splice(from, 1)
        list.splice(at, 0, slug)
        local.value = list
        queueSave()
    }

    function reset() {
        local.value = []
        dirty.value = true
        save()
    }

    function toggleEditing() {
        if (editing.value) save()
        editing.value = !editing.value
    }

    watch(sort, (value) => {
        if (value !== 'mine' && editing.value) toggleEditing()
    })
    onBeforeUnmount(save)

    return { sort, options, games, editing, toggleEditing, move, reset, hasOrder: computed(() => order.value.length > 0) }
}
