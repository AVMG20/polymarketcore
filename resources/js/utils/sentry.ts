import type { App } from 'vue'
import { scrubEvent, scrubSpan } from '#shared/sentry-scrub'

/**
 * Browser errors, page-load timings and Web Vitals go to Rustrak (Sentry-compatible)
 * when the server passes a DSN (NUXT_PUBLIC_SENTRY_DSN). The SDK is loaded on demand,
 * so pages ship none of it without a DSN. Only the player's id is attached: no IP, no
 * component props, no query strings.
 */
export function startSentry(app: App, config: SentryConfig | undefined) {
    if (!config?.dsn) return
    void import('@sentry/vue').then((Sentry) => {
        Sentry.init({
            app,
            dsn: config.dsn,
            environment: config.environment,
            dataCollection: { userInfo: false, urlQueryParams: false },
            attachProps: false,
            integrations: integrations => [
                // No release health: its session envelope asks the server to fill in the IP.
                ...integrations.filter(i => i.name !== 'BrowserSession'),
                Sentry.browserTracingIntegration()
            ],
            tracesSampleRate: Number(config.tracesSampleRate) || 0,
            beforeSend: event => scrubEvent(event),
            beforeSendSpan: span => scrubSpan(span)
        })
        const { me } = useMe()
        watch(() => me.value?.id, id => Sentry.setUser(id ? { id } : null), { immediate: true })
    })
}
