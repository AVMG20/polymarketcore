import { createInertiaApp, Link } from '@inertiajs/vue3'
import { createApp, h, type DefineComponent } from 'vue'
import AppShell from './AppShell.vue'
import DefaultLayout from './layouts/DefaultLayout.vue'
import { startSentry } from './utils/sentry'

void createInertiaApp({
    serverHead: true,
    progress: { color: '#7c5cf0' },
    resolve: async (name) => {
        const pages = import.meta.glob<{ default: DefineComponent }>('./pages/**/*.vue')
        const page = (await pages[`./pages/${name}.vue`]!()).default
        page.layout ??= DefaultLayout
        return page
    },
    setup({ el, App, props, plugin }) {
        const app = createApp({ render: () => h(AppShell, null, () => h(App, props)) })
        app.use(plugin).component('Link', Link).mount(el!)
        startSentry(app, props.initialPage.props.sentry as SentryConfig | undefined)
    },
})
