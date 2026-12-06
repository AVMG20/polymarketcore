import type { Me } from '#shared/types/api'

/** The signed-in player, shared app-wide; the server sends it with every page as the `me` prop. */
const me = ref<Me | null>(null)
let synced = false

/**
 * The signed-in player. Every page visit brings a fresh `me` from the server;
 * update it in place from responses that carry the new value (`setGems` after a
 * claim or a `wallet` bridge message) instead of refetching.
 */
export function useMe() {
    const page = usePage()
    if (!synced) {
        synced = true
        watch(() => page.props.me, value => (me.value = (value as Me | null) ?? null), { immediate: true })
        // A tab left open goes stale (the claim pile rolls over at midnight, gems get
        // spent in a game): refetch when it comes back to the front, at most every 30 s.
        let last = Date.now()
        document.addEventListener('visibilitychange', () => {
            if (document.visibilityState !== 'visible' || !me.value || Date.now() - last < 30_000) return
            last = Date.now()
            refresh().catch(() => null)
        })
    }

    const loggedIn = computed(() => !!me.value)
    const isAdmin = computed(() => me.value?.role === 'admin')

    async function refresh(): Promise<Me | null> {
        try {
            me.value = await apiFetch<Me>('/api/me')
        } catch (e) {
            if (apiErrorStatus(e) !== 401) throw e
            me.value = null
        }
        return me.value
    }

    function setGems(gems: number) {
        if (me.value && Number.isFinite(gems)) me.value = { ...me.value, gems }
    }

    function patch(changes: Partial<Me>) {
        if (me.value) me.value = { ...me.value, ...changes }
    }

    function clear() {
        me.value = null
    }

    return { me, loggedIn, isAdmin, refresh, setGems, patch, clear }
}
