import { toast } from 'vue-sonner'
import type { AppInfo, AppKeyResponse, AppsResponse, VerifyAppResponse } from '#shared/types/api'

export interface NewAppInput {
    id: string
    name: string
    baseUrl: string
    returnUrlPrefixes?: string[]
    repoUrl?: string | null
}

/**
 * Admin app registry. `revealedKey` holds the plaintext key from the last
 * create: it is shown once and never retrievable again.
 */
export function useAdminApps() {
    const { data, pending, error, refresh } = useResource('pnx-admin-apps', () => apiFetch<AppsResponse>('/api/admin/apps'))
    const revealedKey = ref<{ appId: string, apiKey: string } | null>(null)
    const busy = ref(false)

    async function act<T>(fn: () => Promise<T>, fallback: string): Promise<T | null> {
        busy.value = true
        try {
            const res = await fn()
            await refresh()
            clearResource('pnx-games')
            return res
        } catch (e) {
            toast.error(apiErrorMessage(e, fallback))
            return null
        } finally {
            busy.value = false
        }
    }

    async function create(input: NewAppInput) {
        const res = await act(() => apiFetch<AppKeyResponse>('/api/admin/apps', { method: 'POST', body: input }), 'Could not create the app')
        if (res) revealedKey.value = { appId: res.app.id, apiKey: res.apiKey }
        return res
    }

    /** Switch an app on or off. An owner can't switch on what an admin switched off. */
    function setStatus(appId: string, status: AppInfo['status']) {
        return act(() => apiFetch<{ app: AppInfo }>(`/api/admin/apps/${encodeURIComponent(appId)}`, { method: 'PATCH', body: { status } }), 'Could not update the app')
    }

    /** Verify an app, which lists its public games and pays its players' outstanding bounties once. `publish` also makes its drafts public. */
    function verify(appId: string, publish = false) {
        return act(() => apiFetch<VerifyAppResponse>(`/api/admin/apps/${encodeURIComponent(appId)}/verify`, { method: 'POST', body: { publish } }), 'Could not verify the app')
    }

    const apps = computed(() => data.value?.apps ?? [])

    return { apps, pending, error, busy, revealedKey, refresh, create, setStatus, verify }
}
