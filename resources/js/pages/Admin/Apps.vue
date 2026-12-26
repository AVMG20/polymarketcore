<script setup lang="ts">
import { Check, Package, Plus, Search, TriangleAlert } from 'lucide-vue-next'
import { awaitsReview, gameStatus, type GameStatus } from '#shared/game-status'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import type { AppWithGames } from '#shared/types/api'
import type { CreateOwnAppPayload } from '@/composables/useMyApps'

const { apps, pending, error, busy, revealedKey, refresh, create, setStatus, verify } = useAdminApps()

const active = (app: AppWithGames) => app.gameList.filter(g => !g.retired)
/** Connected ones first; within that the longest waiting first (the incoming order). */
const queue = computed(() => apps.value.filter(awaitsReview).sort((a, b) => Number(!!b.lastSeenAt) - Number(!!a.lastSeenAt)))

const search = ref('')
const rest = computed(() => {
    const term = search.value.trim().toLowerCase()
    return apps.value
        .filter(a => !queue.value.includes(a))
        .filter(a => !term || [a.id, a.name, a.owner?.name, ...a.gameList.map(g => g.name)].some(t => t?.toLowerCase().includes(term)))
        .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))
})
const players = (app: AppWithGames) => Math.max(0, ...active(app).map(g => g.weekPlayers))
function appStatus(app: AppWithGames): GameStatus {
    if (app.status === 'disabled') return 'off'
    const all = active(app).map(g => gameStatus(g, app))
    return all.find(s => s === 'live') ?? all[0] ?? 'draft'
}

const verifying = ref<AppWithGames | null>(null)
const publish = ref(false)
const drafts = computed(() => (verifying.value ? active(verifying.value).filter(g => g.visibility === 'draft') : []))
function askVerify(app: AppWithGames) {
    verifying.value = app
    // Verifying an app whose games are all hidden would list nothing.
    publish.value = active(app).every(g => g.visibility === 'draft')
}
const verifyOpen = computed({ get: () => !!verifying.value, set: (open: boolean) => { if (!open) verifying.value = null } })
async function confirmVerify() {
    if (verifying.value && await verify(verifying.value.id, publish.value && drafts.value.length > 0)) {
        verifying.value = null
        router.reload({ only: ['awaitingReview'] })
    }
}

const disabling = ref<AppWithGames | null>(null)
const disableOpen = computed({ get: () => !!disabling.value, set: (open: boolean) => { if (!open) disabling.value = null } })
async function confirmDisable() {
    if (disabling.value) await setStatus(disabling.value.id, 'disabled')
    disabling.value = null
    router.reload({ only: ['awaitingReview'] })
}

const registerOpen = ref(false)
async function register(payload: CreateOwnAppPayload) {
    if (await create(payload)) registerOpen.value = false
}
</script>

<template>
    <div class="space-y-10">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <h1 class="sr-only">Games to review</h1>
            <PnxAdminTabs />
            <Button size="sm" variant="outline" @click="registerOpen = true"><Plus /> Register an app</Button>
        </div>

        <div v-if="pending && !apps.length" class="space-y-4" aria-hidden="true">
            <Skeleton class="h-48 rounded-2xl" />
            <Skeleton class="h-48 rounded-2xl" />
        </div>
        <PnxStateBlock v-else-if="error && !apps.length" :icon="TriangleAlert" tone="error" title="Couldn't load the apps">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>

        <template v-else>
            <section class="space-y-4">
                <h2 class="flex items-center gap-2.5 text-2xl">To review <Badge v-if="queue.length" variant="secondary" class="tabular">{{ queue.length }}</Badge></h2>
                <p v-if="!queue.length" class="flex items-center gap-2 rounded-2xl border bg-card px-4 py-4 text-sm text-muted-foreground"><Check class="size-4 text-success" aria-hidden="true" /> Nothing is waiting. New games show up here by themselves.</p>
                <ul v-else class="space-y-4">
                    <li v-for="app in queue" :key="app.id"><PnxReviewCard :app="app" :busy="busy" @verify="askVerify(app)" @disable="disabling = app" /></li>
                </ul>
            </section>

            <section class="space-y-4">
                <div class="flex flex-wrap items-center justify-between gap-3">
                    <h2 class="text-xl">All other apps</h2>
                    <div class="relative w-full sm:w-64">
                        <Search class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
                        <Input v-model="search" type="search" placeholder="Game, app or maker" class="pl-9" aria-label="Search apps" />
                    </div>
                </div>
                <PnxStateBlock v-if="!rest.length" :icon="Package" :title="search ? 'Nothing found' : 'No apps yet'" />
                <ul v-else class="divide-y rounded-2xl border bg-card">
                    <li v-for="app in rest" :key="app.id" class="relative flex items-center gap-3 px-4 py-3 transition-colors hover:bg-accent/40">
                        <div class="flex shrink-0 -space-x-3">
                            <PnxGameIcon v-for="g in active(app).slice(0, 3)" :key="g.slug" :icon="g.icon" :accent="gameAccent(g)" :name="g.name" size="sm" class="ring-2 ring-card" />
                            <span v-if="!active(app).length" class="flex size-9 items-center justify-center rounded-xl bg-muted text-muted-foreground"><Package class="size-4" aria-hidden="true" /></span>
                        </div>
                        <div class="min-w-0 flex-1">
                            <Link :href="`/settings/developer/apps/${encodeURIComponent(app.id)}`" class="block truncate font-semibold leading-tight outline-none after:absolute after:inset-0 after:content-['']">{{ app.name }}</Link>
                            <p class="truncate text-xs text-muted-foreground">
                                {{ app.owner?.name ?? 'Run by the hub' }} · {{ active(app).length === 0 ? 'no games' : active(app).length === 1 ? '1 game' : `${active(app).length} games` }} · {{ app.lastSeenAt ? `seen ${timeAgo(app.lastSeenAt)}` : 'never connected' }}
                            </p>
                        </div>
                        <span v-if="players(app)" class="shrink-0 text-xs text-muted-foreground max-sm:hidden">{{ players(app) }} {{ players(app) === 1 ? 'player' : 'players' }} this week</span>
                        <PnxStatusPill v-if="active(app).length || app.status === 'disabled'" :status="appStatus(app)" />
                        <Button v-if="app.status === 'active' && !app.verified && active(app).length" size="sm" variant="outline" class="relative z-10" :disabled="busy" @click="askVerify(app)">Verify</Button>
                        <Button v-if="app.status === 'disabled'" size="sm" variant="outline" class="relative z-10" :disabled="busy" @click="setStatus(app.id, 'active')">Enable</Button>
                    </li>
                </ul>
            </section>
        </template>

        <PnxConfirmDialog
            v-model:open="verifyOpen"
            :title="`Verify ${verifying?.name}?`"
            text="Everyone can play its public games, their stars start to count, and players get the gems for levels they already reached."
            action="Verify"
            variant="chunky"
            :busy="busy"
            @confirm="confirmVerify"
        >
            <label v-if="drafts.length" class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 text-sm">
                <input v-model="publish" type="checkbox" class="mt-0.5 size-4 accent-primary">
                <span>
                    <span class="font-semibold">Also make {{ drafts.map(g => g.name).join(', ') }} public</span>
                    <span class="block text-muted-foreground">The maker has {{ drafts.length === 1 ? 'it' : 'them' }} hidden. Without this, {{ drafts.length === 1 ? 'it stays' : 'they stay' }} hidden after you verify.</span>
                </span>
            </label>
        </PnxConfirmDialog>
        <PnxConfirmDialog
            v-model:open="disableOpen"
            :title="`Disable ${disabling?.name}?`"
            text="Nobody can play its games, and only an admin can turn it back on."
            action="Disable"
            :busy="busy"
            @confirm="confirmDisable"
        />

        <Dialog v-model:open="registerOpen">
            <DialogContent class="sm:max-w-lg">
                <DialogHeader>
                    <DialogTitle>Register an app</DialogTitle>
                    <DialogDescription>It becomes yours and still has to be verified.</DialogDescription>
                </DialogHeader>
                <PnxRegisterAppForm :busy="busy" @submit="register" />
            </DialogContent>
        </Dialog>
        <PnxSecretDialog :secret="revealedKey?.apiKey" :title="`API key for ${revealedKey?.appId}`" @close="revealedKey = null">
            Store it as <code class="font-mono">PNX_APP_KEY</code> on the game's server. You only see it now.
        </PnxSecretDialog>
    </div>
</template>
