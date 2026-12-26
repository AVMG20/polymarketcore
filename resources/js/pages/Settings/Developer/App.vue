<script setup lang="ts">
import { ArrowLeft, Code, ExternalLink, Gamepad2, PackageX, TriangleAlert } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'

const REPO_EXAMPLE = 'https://github.com/me/my-game'

const props = defineProps<{ id: string }>()
const id = computed(() => props.id)
const { app, games, pending, error, busy, gameBusy, revealedKey, refresh, updateApp, rotateKey, updateGame } = useMyApp(id)
const { me, isAdmin } = useMe()

const notFound = computed(() => apiErrorStatus(error.value) === 404)
const activeGames = computed(() => games.value.filter(g => !g.retired))
const retiredGames = computed(() => games.value.filter(g => g.retired))
const listed = computed(() => !!app.value?.verified && activeGames.value.some(g => g.visibility === 'public'))
const isOwn = computed(() => !!me.value && app.value?.owner?.id === me.value.id)
const back = computed(() => (isOwn.value || !isAdmin.value ? { to: '/settings/developer', label: 'My games' } : { to: '/admin/apps', label: 'Admin' }))

const form = ref({ name: '', baseUrl: '', prefixes: '', repoUrl: '' })
const saved = ref(false)
const stored = computed(() => ({
    name: app.value?.name ?? '',
    baseUrl: app.value?.baseUrl ?? '',
    prefixes: app.value?.returnUrlPrefixes.join(', ') ?? '',
    repoUrl: app.value?.repoUrl ?? ''
}))
watch(stored, value => (form.value = { ...value }), { immediate: true })
const dirty = computed(() => JSON.stringify(form.value) !== JSON.stringify(stored.value))

async function save() {
    const f = form.value
    // Return addresses left as they were follow the new base URL: the hub's default is the base URL itself.
    const prefixes = f.prefixes === stored.value.prefixes && f.baseUrl !== stored.value.baseUrl
        ? [`${f.baseUrl.trim().replace(/\/+$/, '')}/`]
        : f.prefixes.split(/[\s,]+/).filter(Boolean)
    const res = await updateApp({
        name: f.name.trim(),
        baseUrl: f.baseUrl.trim(),
        returnUrlPrefixes: prefixes.length ? prefixes : undefined,
        repoUrl: f.repoUrl.trim() || null
    })
    if (!res) return
    saved.value = true
    setTimeout(() => (saved.value = false), 2000)
}

const confirmRotate = ref(false)
const confirmDisable = ref(false)
async function rotate() {
    await rotateKey()
    confirmRotate.value = false
}
async function disable() {
    await updateApp({ status: 'disabled' })
    confirmDisable.value = false
}
</script>

<template>
    <div class="space-y-8">
        <Link :href="back.to" class="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground">
            <ArrowLeft class="size-4" aria-hidden="true" /> {{ back.label }}
        </Link>

        <div v-if="pending && !app" class="space-y-4" aria-hidden="true">
            <Skeleton class="h-16 rounded-2xl" />
            <Skeleton class="h-44 rounded-2xl" />
        </div>
        <PnxStateBlock v-else-if="notFound" :icon="PackageX" title="App not found">
            <Button variant="outline" as-child><Link href="/settings/developer">My games</Link></Button>
        </PnxStateBlock>
        <PnxStateBlock v-else-if="!app" :icon="TriangleAlert" tone="error" title="Couldn't load this app">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>

        <template v-else>
            <header class="space-y-2">
                <div class="flex flex-wrap items-center gap-3">
                    <h1 class="min-w-0 truncate text-3xl">{{ app.name }}</h1>
                    <Badge v-if="app.status !== 'active'" variant="destructive">{{ app.disabledByAdmin ? 'Disabled by an admin' : 'Disabled' }}</Badge>
                    <Badge v-if="!isOwn" variant="outline">{{ app.owner ? `Made by ${app.owner.name}` : 'Run by the hub' }}</Badge>
                </div>
                <p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                    <a :href="app.baseUrl" target="_blank" rel="noopener noreferrer" class="inline-flex min-w-0 items-center gap-1 hover:text-foreground">
                        <ExternalLink class="size-3.5 shrink-0" aria-hidden="true" /><span class="truncate">{{ app.baseUrl.replace(/^https?:\/\//, '') }}</span>
                    </a>
                    <a v-if="app.repoUrl" :href="app.repoUrl" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex min-w-0 items-center gap-1 hover:text-foreground">
                        <Code class="size-3.5 shrink-0" aria-hidden="true" /><span class="truncate">{{ app.repoUrl.replace(/^https?:\/\//, '') }}</span>
                    </a>
                    <span>{{ app.lastSeenAt ? `Last seen ${timeAgo(app.lastSeenAt)}` : 'Never connected' }}</span>
                </p>
            </header>

            <PnxLaunchChecklist v-if="!listed && app.status === 'active'" :app="app" :games="games" />

            <section class="space-y-4">
                <h2 class="text-xl">Games</h2>
                <PnxStateBlock v-if="!activeGames.length" :icon="Gamepad2" title="No games yet" text="They show up here as soon as the game's server sends its manifest.">
                    <Button size="sm" variant="outline" as-child><Link href="/developers">Agent guide</Link></Button>
                </PnxStateBlock>
                <ul v-else class="divide-y overflow-hidden rounded-2xl border bg-card">
                    <li v-for="g in activeGames" :key="g.slug">
                        <PnxManageGameRow :game="g" :app="app" :busy="gameBusy === g.slug" @publish="updateGame(g.slug, { visibility: $event ? 'public' : 'draft' })" />
                    </li>
                </ul>
                <p v-if="retiredGames.length" class="text-sm text-muted-foreground">
                    Retired, because the manifest no longer has {{ retiredGames.length === 1 ? 'it' : 'them' }}: {{ retiredGames.map(g => g.name).join(', ') }}.
                </p>
            </section>

            <section class="space-y-4">
                <h2 class="text-xl">Settings</h2>
                <div class="divide-y rounded-2xl border bg-card">
                    <form class="grid gap-5 p-4 sm:grid-cols-2 sm:p-5" @submit.prevent="save">
                        <div class="space-y-1.5">
                            <Label for="app-name">Name</Label>
                            <Input id="app-name" v-model="form.name" maxlength="60" required />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="app-repo">Code <span class="font-normal text-muted-foreground">(optional, shown to players)</span></Label>
                            <Input id="app-repo" v-model="form.repoUrl" type="url" inputmode="url" :placeholder="REPO_EXAMPLE" maxlength="500" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="app-base">Where it runs</Label>
                            <Input id="app-base" v-model="form.baseUrl" type="url" inputmode="url" required />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="app-prefixes">Return addresses</Label>
                            <Input id="app-prefixes" v-model="form.prefixes" aria-describedby="app-prefixes-help" required />
                            <p id="app-prefixes-help" class="text-xs text-muted-foreground">Where players may land after signing in from your own site. Separate several with commas.</p>
                        </div>
                        <div class="sm:col-span-2">
                            <Button type="submit" variant="chunky" :disabled="busy || !dirty">{{ saved && !dirty ? 'Saved' : 'Save' }}</Button>
                        </div>
                    </form>
                    <div class="flex flex-wrap items-center justify-between gap-3 p-4 sm:p-5">
                        <div class="min-w-0">
                            <p class="font-semibold">API key</p>
                            <p class="text-sm text-muted-foreground">Lost it or leaked it? Make a new one. The old key stops working at once.</p>
                        </div>
                        <Button variant="outline" :disabled="busy" @click="confirmRotate = true">New key</Button>
                    </div>
                    <div class="flex flex-wrap items-center justify-between gap-3 p-4 sm:p-5">
                        <div class="min-w-0">
                            <p class="font-semibold">{{ app.status === 'active' ? 'Take offline' : 'Offline' }}</p>
                            <p class="text-sm text-muted-foreground">
                                <template v-if="app.status === 'active'">Nobody can play its games and their stars stop counting. You can turn it back on.</template>
                                <template v-else-if="app.disabledByAdmin && isOwn">An admin disabled this app. Ask an admin to turn it back on.</template>
                                <template v-else>Its games can't be played until you turn it back on.</template>
                            </p>
                        </div>
                        <Button v-if="app.status === 'active'" variant="outline" class="text-destructive hover:text-destructive" :disabled="busy" @click="confirmDisable = true">Disable</Button>
                        <Button v-else-if="!(app.disabledByAdmin && isOwn)" variant="chunky" :disabled="busy" @click="updateApp({ status: 'active' })">Enable</Button>
                    </div>
                </div>
            </section>
        </template>

        <PnxConfirmDialog
            v-model:open="confirmRotate"
            :title="`New API key for ${app?.name}?`"
            text="The game can't reach Polynux until its server has the new key."
            action="Make a new key"
            :busy="busy"
            @confirm="rotate"
        />
        <PnxConfirmDialog v-model:open="confirmDisable" :title="`Disable ${app?.name}?`" text="Its games go offline for everyone." action="Disable" :busy="busy" @confirm="disable" />
        <PnxSecretDialog :secret="revealedKey?.apiKey" :title="`API key for ${revealedKey?.appId}`" @close="revealedKey = null">
            Store it as <code class="font-mono">PNX_APP_KEY</code> on your game's server. You only see it now.
        </PnxSecretDialog>
    </div>
</template>
