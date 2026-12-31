<script setup lang="ts">
import { useIntervalFn } from '@vueuse/core'
import { ChevronRight, KeyRound, Plus, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { MAX_DEVELOPER_APPS } from '#shared/economy'
import type { AppWithGames } from '#shared/types/api'
import type { CreateOwnAppPayload } from '@/composables/useMyApps'

const { apps: oldestFirst, pending, error, busy, revealedKey, refresh, create, updateGame } = useMyApps()
const apps = computed(() => [...oldestFirst.value].reverse())
const { tokens, max, busy: tokenBusy, revealed, create: createToken, revoke } = useDeveloperTokens()

const activeApps = computed(() => apps.value.filter(a => a.status === 'active').length)
const games = (app: AppWithGames) => app.gameList.filter(g => !g.retired)

const query = useQuery()
// `?add` (from the guide page) opens the dialog at once.
const addOpen = ref(query.get('add') !== undefined && apps.value.length > 0)
onMounted(() => query.set({ add: undefined }))
async function register(payload: CreateOwnAppPayload) {
    if (await create(payload)) addOpen.value = false
}
// An agent may be adding a game right now: pick it up without a reload.
useIntervalFn(() => {
    if (document.visibilityState === 'visible' && !busy.value) void refresh()
}, 10_000)

const tokenName = ref('')
async function submitToken() {
    if (await createToken(tokenName.value.trim())) tokenName.value = ''
}
const revoking = ref<{ id: string, name: string } | null>(null)
const revokeOpen = computed({ get: () => !!revoking.value, set: (open: boolean) => { if (!open) revoking.value = null } })
async function confirmRevoke() {
    if (revoking.value) await revoke(revoking.value.id)
    revoking.value = null
}
</script>

<template>
    <div class="space-y-12">
        <section class="space-y-5">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <h1 class="text-3xl">My games</h1>
                <Button v-if="apps.length" variant="chunky" @click="addOpen = true"><Plus /> Add a game</Button>
            </div>

            <div v-if="pending && !apps.length" class="space-y-4" aria-hidden="true">
                <Skeleton class="h-36 rounded-2xl" />
                <Skeleton class="h-36 rounded-2xl" />
            </div>
            <PnxStateBlock v-else-if="error && !apps.length" :icon="TriangleAlert" tone="error" title="Couldn't load your games">
                <Button variant="outline" @click="refresh()">Try again</Button>
            </PnxStateBlock>

            <div v-else-if="!apps.length" class="rounded-2xl border bg-card p-5 sm:p-7">
                <h2 class="mb-4 text-xl">Add your first game</h2>
                <PnxAddGame :busy="busy === '__create__'" @register="register" />
            </div>

            <ul v-else class="space-y-5">
                <li v-for="app in apps" :key="app.id" class="overflow-hidden rounded-2xl border bg-card">
                    <Link
                        :href="`/settings/developer/apps/${encodeURIComponent(app.id)}`"
                        class="group flex items-center gap-3 border-b bg-muted/30 px-4 py-2.5 text-sm outline-none transition-colors hover:bg-accent/50 focus-visible:bg-accent"
                    >
                        <span class="truncate font-semibold">{{ app.name }}</span>
                        <span class="truncate text-muted-foreground max-sm:hidden">{{ app.baseUrl.replace(/^https?:\/\//, '') }}</span>
                        <span class="ml-auto inline-flex shrink-0 items-center gap-1 text-muted-foreground group-hover:text-foreground">Settings and key <ChevronRight class="size-4" aria-hidden="true" /></span>
                    </Link>
                    <ul v-if="games(app).length" class="divide-y">
                        <li v-for="g in games(app)" :key="g.slug">
                            <PnxManageGameRow :game="g" :app="app" :busy="busy === g.slug" @publish="updateGame(app.id, g.slug, { visibility: $event ? 'public' : 'draft' })" />
                        </li>
                    </ul>
                    <p v-else class="px-4 py-5 text-sm text-muted-foreground">
                        {{ app.lastSeenAt ? 'Connected, but it has no games yet.' : "Waiting for your game's server to connect." }}
                        <Link :href="`/settings/developer/apps/${encodeURIComponent(app.id)}`" class="font-medium text-primary hover:underline">See what's left</Link>
                    </p>
                </li>
            </ul>
        </section>

        <section id="agent" class="scroll-mt-20 space-y-4">
            <div>
                <h2 class="text-xl">Feedback in Claude</h2>
                <p class="max-w-prose text-sm text-muted-foreground">
                    Connect Claude Code once. Then ask it to report a bug you ran into, or to go through the open feedback on your own games and fix it.
                </p>
            </div>
            <PnxConnectAgent />
        </section>

        <section class="space-y-4">
            <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
                <div>
                    <h2 class="text-xl">Developer tokens</h2>
                    <p class="text-sm text-muted-foreground">With a token, a coding agent can manage your games and write feedback in your name.</p>
                </div>
                <form class="flex w-full gap-2 sm:w-auto" @submit.prevent="submitToken">
                    <Input v-model="tokenName" placeholder="Token name" aria-label="Token name" maxlength="60" class="sm:w-52" required />
                    <Button type="submit" variant="outline" :disabled="tokenBusy || tokens.length >= max">Create</Button>
                </form>
            </div>
            <ul v-if="tokens.length" class="divide-y rounded-2xl border bg-card">
                <li v-for="t in tokens" :key="t.id" class="flex items-center gap-3 px-4 py-2.5">
                    <KeyRound class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    <p class="min-w-0 flex-1 truncate text-sm">
                        <span class="font-semibold">{{ t.name }}</span>
                        <span class="tabular ml-2 text-xs text-muted-foreground">{{ t.prefix }}…</span>
                    </p>
                    <span class="shrink-0 text-xs text-muted-foreground">{{ t.lastUsedAt ? `used ${timeAgo(t.lastUsedAt)}` : 'never used' }}</span>
                    <Button size="sm" variant="ghost" class="text-destructive hover:text-destructive" :disabled="tokenBusy" @click="revoking = t">Revoke</Button>
                </li>
            </ul>
            <p class="text-sm text-muted-foreground">
                Want to know how it works? Read the <Link href="/developers" class="font-medium text-primary hover:underline">agent guide</Link>.
            </p>
        </section>

        <Dialog v-model:open="addOpen">
            <DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
                <DialogHeader>
                    <DialogTitle>Add a game</DialogTitle>
                    <DialogDescription>
                        <template v-if="activeApps >= MAX_DEVELOPER_APPS">You have {{ MAX_DEVELOPER_APPS }} apps, the most you can have. Disable one, or add the game to an app you already have.</template>
                        <template v-else>{{ activeApps }} of {{ MAX_DEVELOPER_APPS }} apps in use. One app can hold several games.</template>
                    </DialogDescription>
                </DialogHeader>
                <PnxAddGame :busy="busy === '__create__'" @register="register" />
            </DialogContent>
        </Dialog>

        <PnxConfirmDialog
            v-model:open="revokeOpen"
            :title="`Revoke ${revoking?.name}?`"
            text="Agents using it can't manage your games or write feedback any more. The games stay up."
            action="Revoke"
            :busy="tokenBusy"
            @confirm="confirmRevoke"
        />
        <PnxSecretDialog :secret="revealed?.secret" :title="revealed?.token.name ?? ''" @close="revealed = null" />
        <PnxSecretDialog :secret="revealedKey?.apiKey" :title="`API key for ${revealedKey?.appId}`" @close="revealedKey = null">
            Store it as <code class="font-mono">PNX_APP_KEY</code> on your game's server. You only see it now.
        </PnxSecretDialog>
    </div>
</template>
