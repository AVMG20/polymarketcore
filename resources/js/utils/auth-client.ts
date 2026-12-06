/**
 * Sign-in, sign-up, sign-out, the Discord login and account settings, against
 * the hub's /api/auth endpoints (better-auth's paths and shapes, so the
 * composables kept their calls). Every call resolves `{ data, error }`.
 */
type Result<T> = Promise<{ data: T | null, error: { message: string, status: number } | null }>

async function call<T>(path: string, body?: unknown, method = 'POST'): Result<T> {
    try {
        const data = await apiFetch<T>(`/api/auth${path}`, { method, body })
        return { data, error: null }
    } catch (e) {
        return { data: null, error: { message: apiErrorMessage(e, 'Something went wrong'), status: apiErrorStatus(e) ?? 0 } }
    }
}

async function redirectTo(path: string, body: unknown) {
    const res = await call<{ url: string, redirect: boolean }>(path, body)
    if (res.data?.url) window.location.href = res.data.url
    return res
}

export const authClient = {
    signIn: {
        email: (body: { email: string, password: string }) => call<{ redirect: boolean, token: string, user: { id: string } }>('/sign-in/email', body),
        social: (body: { provider: 'discord', callbackURL?: string }) => redirectTo('/sign-in/social', body)
    },
    signUp: {
        email: (body: { name: string, email: string, password: string }) => call<{ token: string, user: { id: string } }>('/sign-up/email', body)
    },
    signOut: () => call<{ success: boolean }>('/sign-out', {}),
    listAccounts: () => call<{ providerId: string }[]>('/list-accounts', undefined, 'GET'),
    changePassword: (body: { currentPassword: string, newPassword: string, revokeOtherSessions?: boolean }) => call<{ token: string | null, user: { id: string } }>('/change-password', body),
    linkSocial: (body: { provider: 'discord', callbackURL?: string }) => redirectTo('/link-social', body),
    resetPassword: (body: { newPassword: string, token: string }) => call<{ status: boolean }>('/reset-password', body),
    updateUser: (body: { name?: string, image?: string | null }) => call<{ status: boolean }>('/update-user', body)
}
