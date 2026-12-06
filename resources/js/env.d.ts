/// <reference types="vite/client" />

import type { Me } from '#shared/types/api'

declare global {
    interface SentryConfig {
        dsn: string
        environment: string
        tracesSampleRate: number
    }
}

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            me: Me | null
            sentry: SentryConfig
            preload: Record<string, unknown>
        }
    }
}

export {}
