import { useDocumentVisibility } from '@vueuse/core'
import { toast } from 'vue-sonner'
import type { FeedbackDetailResponse, FeedbackKind, FeedbackListResponse, FeedbackOutcome, FeedbackStatus, FeedbackThread, MyFeedbackResponse } from '#shared/types/api'

export interface NewFeedback {
    kind: FeedbackKind
    title: string
    body: string
}

const feedbackPath = (slug: string) => `/api/games/${encodeURIComponent(slug)}/feedback`

/** Games whose feedback changed in this tab: going back shows the page as it was, so its lists load again. */
const changed = new Set<string>()

/** Threads from an endpoint that pages with `before`, newest first; `more()` loads older ones. */
function useThreadPages<T extends MyFeedbackResponse>(key: () => string, path: () => string, query: () => Record<string, string> = () => ({})) {
    const { data, pending, error, refresh } = useResource(key, () => apiFetch<T>(path(), { query: query() }))
    const older = ref<FeedbackThread[]>([])
    const olderLeft = ref<boolean | null>(null)
    const loadingMore = ref(false)
    watch(data, () => {
        older.value = []
        olderLeft.value = null
    })

    const threads = computed(() => [...(data.value?.threads ?? []), ...older.value])
    const hasMore = computed(() => olderLeft.value ?? data.value?.more ?? false)

    async function more() {
        const last = threads.value.at(-1)
        const page = data.value
        if (!last || loadingMore.value) return
        loadingMore.value = true
        try {
            const res = await apiFetch<T>(path(), { query: { ...query(), before: last.id } })
            // The other tab may have been picked meanwhile.
            if (data.value !== page) return
            older.value.push(...res.threads)
            olderLeft.value = res.more
        } catch (e) {
            toast.error(apiErrorMessage(e, "Couldn't load more feedback"))
        } finally {
            loadingMore.value = false
        }
    }

    return { data, threads, pending, error, refresh, hasMore, loadingMore, more }
}

/** A game's feedback threads with one status. */
export function useFeedbackList(slug: MaybeRefOrGetter<string>, status: MaybeRefOrGetter<FeedbackStatus> = 'open') {
    const list = useThreadPages<FeedbackListResponse>(
        () => `pnx-feedback-${toValue(slug)}-${toValue(status)}`,
        () => feedbackPath(toValue(slug)),
        () => ({ status: toValue(status) })
    )
    onMounted(() => { if (changed.has(toValue(slug))) void list.refresh() })

    return list
}

/** The threads the player opened, on every game. */
export function useMyFeedback() {
    const list = useThreadPages<MyFeedbackResponse>(() => 'pnx-my-feedback', () => '/api/me/feedback')
    onMounted(() => { if (changed.size) void list.refresh() })

    return list
}

/** Opens a feedback thread; null (and a toast) on failure. */
export function useNewFeedback(slug: MaybeRefOrGetter<string>) {
    const busy = ref(false)

    async function send(body: NewFeedback): Promise<FeedbackDetailResponse | null> {
        busy.value = true
        try {
            const thread = await apiFetch<FeedbackDetailResponse>(feedbackPath(toValue(slug)), { method: 'POST', body })
            changed.add(toValue(slug))
            return thread
        } catch (e) {
            toast.error(apiErrorMessage(e, "Couldn't send your feedback"))
            return null
        } finally {
            busy.value = false
        }
    }

    return { busy, send }
}

/** One feedback thread: reply, close or reopen it, say "me too", delete it or a reply. */
export function useFeedbackThread(slug: MaybeRefOrGetter<string>, id: MaybeRefOrGetter<string>) {
    const path = () => `${feedbackPath(toValue(slug))}/${encodeURIComponent(toValue(id))}`
    const { data, pending, error, refresh } = useResource(() => `pnx-feedback-thread-${toValue(id)}`, () => apiFetch<FeedbackDetailResponse>(path()))
    const busy = ref(false)

    // A reply, close or reopen by someone else shows at once, and what the player sees here is read.
    const { latest, unread, markRead } = useNotifications()
    const visibility = useDocumentVisibility()
    watch(latest, (n) => { if (n?.feedbackId === toValue(id)) void refresh() })
    watch([unread, visibility, () => toValue(id)], () => {
        if (unread.value && visibility.value === 'visible') void markRead({ feedback: toValue(id) })
    }, { immediate: true })

    async function run<T>(fallback: string, request: () => Promise<T>): Promise<T | null> {
        busy.value = true
        try {
            const res = await request()
            changed.add(toValue(slug))
            return res
        } catch (e) {
            toast.error(apiErrorMessage(e, fallback))
            return null
        } finally {
            busy.value = false
        }
    }

    async function change(fallback: string, url: string, method: string, body?: unknown): Promise<boolean> {
        const thread = await run(fallback, () => apiFetch<FeedbackDetailResponse>(url, { method, body }))
        if (thread) data.value = thread
        return !!thread
    }

    const reply = (body: string) => change("Couldn't send your reply", `${path()}/replies`, 'POST', { body })
    const removeReply = (replyId: string) => change("Couldn't delete the reply", `${path()}/replies/${encodeURIComponent(replyId)}`, 'DELETE')
    const close = (how: { outcome?: FeedbackOutcome, note?: string } = {}) => change("Couldn't close this", path(), 'PATCH', { open: false, ...how })
    const reopen = () => change("Couldn't reopen this", path(), 'PATCH', { open: true })
    const setMeToo = (meToo: boolean) => change("Couldn't save this", `${path()}/me-too`, meToo ? 'PUT' : 'DELETE')
    const remove = async () => !!(await run("Couldn't delete this", () => apiFetch<{ deleted: true }>(path(), { method: 'DELETE' })))

    return { data, pending, error, refresh, busy, reply, removeReply, close, reopen, setMeToo, remove }
}
