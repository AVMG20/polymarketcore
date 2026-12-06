/**
 * The page's query string as reactive state. `set` changes the address in
 * place (history.replaceState), without a visit, as the Nuxt pages'
 * router.replace({ query }) did.
 */
const version = ref(0)

export function useQuery() {
    const page = usePage()
    const params = computed(() => {
        void version.value
        void page.url
        return new URLSearchParams(window.location.search)
    })

    function get(key: string): string | undefined {
        return params.value.get(key) ?? undefined
    }

    function set(changes: Record<string, string | undefined>) {
        const next = new URLSearchParams(window.location.search)
        for (const [key, value] of Object.entries(changes)) {
            if (value === undefined) next.delete(key)
            else next.set(key, value)
        }
        const search = next.size ? `?${next}` : ''
        window.history.replaceState(window.history.state, '', `${window.location.pathname}${search}${window.location.hash}`)
        version.value++
    }

    return { get, set, params }
}
