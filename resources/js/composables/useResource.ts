import type { MaybeRefOrGetter, WatchSource } from 'vue'

/** Loaded data by key, shared by every component that reads the same key (like Nuxt's useAsyncData). */
const cache = reactive(new Map<string, unknown>())

/** Data another page already loaded under key, or null (it is not fetched). */
export function cachedResource<T>(key: string) {
    return computed(() => (cache.get(key) as T | undefined) ?? null)
}

/** Forget cached data so the next reader fetches it again. */
export function clearResource(key: string) {
    cache.delete(key)
}

/**
 * Data for a page from the session API. The server sends the first paint's
 * data with the page (the `preload` prop, by the same key), so pages render
 * at once; `refresh()` fetches it again, and a changed key loads the new data.
 */
export function useResource<T>(key: MaybeRefOrGetter<string>, fetcher: () => Promise<T>, options: { watch?: WatchSource[] } = {}) {
    const page = usePage()
    const pending = ref(false)
    const error = ref<unknown>(null)
    const k = computed(() => toValue(key))

    const data = computed<T | null>({
        get: () => (cache.get(k.value) as T | undefined) ?? null,
        set: value => cache.set(k.value, value)
    })

    async function refresh() {
        const forKey = k.value
        pending.value = true
        error.value = null
        try {
            const value = await fetcher()
            cache.set(forKey, value)
        } catch (e) {
            if (forKey === k.value) error.value = e
        } finally {
            if (forKey === k.value) pending.value = false
        }
    }

    function load() {
        const preload = (page.props.preload as Record<string, unknown> | undefined)?.[k.value]
        if (preload !== undefined) {
            cache.set(k.value, preload)
            error.value = null
            return
        }
        if (!cache.has(k.value)) void refresh()
    }

    watch(k, load, { immediate: true })
    watch(() => (page.props.preload as Record<string, unknown> | undefined)?.[k.value], (value) => {
        if (value !== undefined) cache.set(k.value, value)
    })
    if (options.watch?.length) watch(options.watch, () => void refresh())

    return { data, pending, error, refresh }
}
