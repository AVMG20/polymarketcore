/**
 * Sign in, sign up and sign out. After a successful sign-in the player is sent
 * to `?redirect` (an in-app path; `/connect` and other server routes get a full
 * navigation).
 */
export function useAuthActions() {
    const { clear } = useMe()
    const query = useQuery()
    const pending = ref(false)
    const error = ref<string | null>(null)

    const redirectTarget = computed(() => safeRedirect(query.get('redirect')))

    function continueAfterAuth() {
        const target = redirectTarget.value
        if (target.startsWith('/connect') || target.startsWith('/api/')) {
            window.location.replace(target)
            return
        }
        router.visit(target, { replace: true })
    }

    async function run(action: () => Promise<{ error?: { message?: string } | null }>, fallback: string) {
        pending.value = true
        error.value = null
        try {
            const res = await action()
            if (res.error) {
                error.value = res.error.message || fallback
                return false
            }
            continueAfterAuth()
            return true
        } catch (e) {
            error.value = apiErrorMessage(e, fallback)
            return false
        } finally {
            pending.value = false
        }
    }

    const signIn = (email: string, password: string) =>
        run(() => authClient.signIn.email({ email, password }), 'Could not sign in')

    const signUp = (name: string, email: string, password: string) =>
        run(() => authClient.signUp.email({ name, email, password }), 'Could not create your account')

    async function signInWithDiscord() {
        const callbackURL = redirectTarget.value
        await authClient.signIn.social({ provider: 'discord', callbackURL })
    }

    async function signOut() {
        await authClient.signOut()
        clear()
        router.visit('/login')
    }

    return { signIn, signUp, signInWithDiscord, signOut, pending, error, redirectTarget }
}

/** Public hub settings (`GET /api/config`). */
export const useHubConfig = () =>
    useResource('pnx-config', () => apiFetch<{ discord: boolean }>('/api/config'))
