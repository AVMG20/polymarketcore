import { toast } from 'vue-sonner'
import type { AppNotification, NotificationsResponse } from '#shared/types/api'

const unread = ref(0)
const items = ref<AppNotification[]>([])
const hasMore = ref(false)
const loaded = ref(false)
const pending = ref(false)
const failed = ref(false)
/** The last one that came in while the page was open. */
const latest = shallowRef<AppNotification | null>(null)
let listening = false

function reset() {
    unread.value = 0
    items.value = []
    hasMore.value = false
    loaded.value = false
    latest.value = null
}

function listen() {
    listening = true
    onHubMessage((message) => {
        if (message.unread !== undefined) unread.value = message.unread
        const added = message.notification
        if (!added) return
        if (loaded.value && !items.value.some(n => n.id === added.id)) items.value = [added, ...items.value]
        latest.value = added
    })
    const { me } = useMe()
    watch(() => me.value?.id, reset, { flush: 'sync' })
}

/**
 * The player's notifications, shared app-wide. The presence socket keeps
 * `unread` right and brings new ones in; `load()` fetches the list.
 */
export function useNotifications() {
    usePresence()
    if (!listening) effectScope(true).run(listen)

    async function load() {
        pending.value = true
        failed.value = false
        try {
            const res = await apiFetch<NotificationsResponse>('/api/me/notifications')
            items.value = res.notifications
            hasMore.value = res.more
            unread.value = res.unread
            loaded.value = true
        } catch {
            failed.value = true
        } finally {
            pending.value = false
        }
    }

    async function more() {
        const last = items.value.at(-1)
        if (!last || pending.value) return
        pending.value = true
        try {
            const res = await apiFetch<NotificationsResponse>('/api/me/notifications', { query: { before: last.id } })
            items.value = [...items.value, ...res.notifications]
            hasMore.value = res.more
        } catch (e) {
            toast.error(apiErrorMessage(e, "Couldn't load more notifications"))
        } finally {
            pending.value = false
        }
    }

    /** Up to and including one, or all about a feedback thread. The listed items keep their dot until the next `load()`. */
    async function markRead(which: { through: string } | { feedback: string }) {
        try {
            unread.value = (await apiFetch<{ unread: number }>('/api/me/notifications/read', { method: 'POST', body: which })).unread
        } catch { /* they stay unread, which is harmless */ }
    }

    return { unread, items, hasMore, loaded, pending, failed, latest, load, more, markRead }
}
