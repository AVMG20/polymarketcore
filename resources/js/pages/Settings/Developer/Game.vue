<script setup lang="ts">
import { ArrowLeft, Gamepad2, Play, RotateCcw, Search, TriangleAlert } from 'lucide-vue-next'
import { GAME_ICON_NAMES } from '#shared/game-icons'
import { GAME_STATUS, gameStatus } from '#shared/game-status'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import type { GameSummary } from '#shared/types/api'

const EXAMPLES = {
    cover: 'https://mygame.example.com/cover.jpg',
    video: 'https://youtu.be/…',
    icon: 'https://mygame.example.com/icon.png',
    svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">…</svg>'
}

const props = defineProps<{ id: string, slug: string }>()
const { app, games, pending, gameBusy, refresh, updateGame } = useMyApp(() => props.id)
const game = computed(() => games.value.find(g => g.slug === props.slug) ?? null)
const { form, iconMode, icons, icon, changes, dirty, reset } = useGameEditor(game)
const busy = computed(() => gameBusy.value === props.slug)
const status = computed(() => (app.value && game.value ? gameStatus(game.value, app.value) : 'draft'))
const levels = computed(() => (game.value?.stars ?? []).filter(s => !s.retired))
const appPath = computed(() => `/settings/developer/apps/${encodeURIComponent(props.id)}`)

async function save() {
    if (dirty.value && await updateGame(props.slug, changes.value)) reset()
}

const accent = computed(() => gameAccent({ slug: props.slug, accent: form.accent.trim() || null }))
const pickedColor = computed({
    get: () => (/^#[0-9a-f]{6}$/i.test(form.accent.trim()) ? form.accent.trim() : '#7c5cff'),
    set: (value: string) => (form.accent = value)
})

const iconModes = [{ value: 'lucide' as const, label: 'Icons' }, { value: 'url' as const, label: 'Image' }, { value: 'svg' as const, label: 'SVG' }]
const iconQuery = ref('')
const iconNames = computed(() => GAME_ICON_NAMES.filter(n => n.includes(iconQuery.value.trim().toLowerCase())))
const iconComponent = (name: string) => {
    const resolved = resolveGameIcon(`lucide:${name}`)
    return 'component' in resolved ? resolved.component : null
}

/** The card as players will see it, with the unsaved changes. */
const preview = computed<GameSummary | null>(() => {
    const g = game.value
    const a = app.value
    if (!g || !a) return null
    return {
        slug: g.slug,
        name: form.name.trim() || g.name,
        tagline: form.tagline.trim() || null,
        description: null,
        playPath: g.playPath,
        icon: icon.value,
        cover: form.cover.trim() || null,
        video: form.video.trim() || null,
        accent: form.accent.trim() || null,
        position: 0,
        visibility: g.visibility,
        counts: g.counts,
        offline: false,
        app: { id: a.id, name: a.name, origin: a.baseUrl, verified: a.verified, repoUrl: a.repoUrl, owner: a.owner && { ...a.owner, emblem: null, prestige: 0 } },
        stars: [],
        maxStars: levels.value.length,
        me: null,
        createdAt: g.createdAt,
        players: 0,
        playSeconds: g.weekSeconds,
        weekPlayers: g.weekPlayers,
        hot: false,
        playedAt: null
    }
})
</script>

<template>
    <div class="space-y-8">
        <Link :href="appPath" class="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground">
            <ArrowLeft class="size-4" aria-hidden="true" /> {{ app?.name ?? 'Back' }}
        </Link>

        <Skeleton v-if="pending && !app" class="h-96 rounded-2xl" aria-hidden="true" />
        <PnxStateBlock v-else-if="!app" :icon="TriangleAlert" tone="error" title="Couldn't load this game">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>
        <PnxStateBlock v-else-if="!game || game.retired" :icon="Gamepad2" :title="game ? `${game.name} is retired` : 'Game not found'" :text="game ? 'It is no longer in the app\'s manifest. Add it back there to edit it.' : undefined">
            <Button variant="outline" as-child><Link :href="appPath">Back to the app</Link></Button>
        </PnxStateBlock>

        <template v-else>
            <header class="flex flex-wrap items-center gap-3">
                <h1 class="min-w-0 truncate text-3xl">{{ game.name }}</h1>
                <PnxStatusPill :status="status" />
                <div class="ml-auto flex gap-2">
                    <Button variant="ghost" as-child><Link :href="`/games/${game.slug}`">Game page</Link></Button>
                    <Button v-if="app.status === 'active'" variant="outline" as-child><Link :href="`/play/${game.slug}`"><Play /> Play</Link></Button>
                </div>
            </header>

            <div class="grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_20rem]">
                <form id="game-form" class="space-y-8 max-lg:order-2" @submit.prevent="save">
                    <section class="space-y-5">
                        <h2 class="text-xl">Listing</h2>
                        <div class="space-y-1.5">
                            <Label for="game-name">Name</Label>
                            <Input id="game-name" v-model="form.name" maxlength="60" required />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="game-tagline">Tagline</Label>
                            <Input id="game-tagline" v-model="form.tagline" placeholder="What you do in it, in one line" maxlength="120" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="game-description">Description</Label>
                            <Textarea id="game-description" v-model="form.description" rows="7" maxlength="10000" placeholder="How to play, controls, tips" aria-describedby="game-description-help" />
                            <p id="game-description-help" class="text-xs text-muted-foreground">Markdown works. It shows on the game's page.</p>
                        </div>
                    </section>

                    <section class="space-y-5 border-t pt-8">
                        <h2 class="text-xl">Look</h2>
                        <div class="space-y-1.5">
                            <Label for="game-cover">Cover image</Label>
                            <Input id="game-cover" v-model="form.cover" type="url" inputmode="url" :placeholder="EXAMPLES.cover" maxlength="500" aria-describedby="game-cover-help" />
                            <p id="game-cover-help" class="text-xs text-muted-foreground">A wide image, 16:9, at least 1280 pixels across.</p>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="game-video">Trailer <span class="font-normal text-muted-foreground">(optional)</span></Label>
                            <Input id="game-video" v-model="form.video" type="url" inputmode="url" :placeholder="EXAMPLES.video" maxlength="500" aria-describedby="game-video-help" />
                            <p id="game-video-help" class="text-xs text-muted-foreground">A YouTube link, or an .mp4 or .webm file. It plays on the game's page and when someone hovers over the card.</p>
                        </div>
                        <div class="space-y-3">
                            <div class="flex flex-wrap items-center justify-between gap-2">
                                <Label id="game-icon-label">Icon</Label>
                                <PnxSegmented v-model="iconMode" :options="iconModes" label="Kind of icon" />
                            </div>
                            <div v-if="iconMode === 'lucide'" class="rounded-xl border bg-card">
                                <div class="flex items-center gap-2 border-b px-3">
                                    <Search class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                                    <input v-model="iconQuery" type="search" placeholder="Search icons" aria-label="Search icons" class="h-10 w-full bg-transparent text-sm outline-none placeholder:text-muted-foreground">
                                </div>
                                <div class="grid max-h-44 grid-cols-[repeat(auto-fill,minmax(2.5rem,1fr))] gap-1 overflow-y-auto p-2" role="group" aria-labelledby="game-icon-label">
                                    <button
                                        v-for="name in iconNames"
                                        :key="name"
                                        type="button"
                                        :title="name"
                                        :aria-label="name"
                                        :aria-pressed="icons.lucide === `lucide:${name}`"
                                        class="flex aspect-square items-center justify-center rounded-lg text-muted-foreground outline-none transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                                        @click="icons.lucide = icons.lucide === `lucide:${name}` ? '' : `lucide:${name}`"
                                    ><component :is="iconComponent(name)" class="size-5" /></button>
                                    <p v-if="!iconNames.length" class="col-span-full py-4 text-center text-sm text-muted-foreground">No icon called that</p>
                                </div>
                            </div>
                            <Input v-else-if="iconMode === 'url'" v-model="icons.url" type="url" inputmode="url" :placeholder="EXAMPLES.icon" maxlength="500" aria-labelledby="game-icon-label" />
                            <Textarea v-else v-model="icons.svg" rows="5" class="font-mono md:text-xs" :placeholder="EXAMPLES.svg" aria-labelledby="game-icon-label" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="game-accent">Colour</Label>
                            <div class="flex items-center gap-2">
                                <label class="relative size-9 shrink-0 cursor-pointer overflow-hidden rounded-lg border has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/50" :style="{ background: accent }">
                                    <input v-model="pickedColor" type="color" class="absolute inset-0 size-full cursor-pointer opacity-0" aria-label="Pick a colour">
                                </label>
                                <Input id="game-accent" v-model="form.accent" placeholder="Automatic" pattern="#[0-9a-fA-F]{6}" title="A colour like #7c5cff" maxlength="7" class="w-32 font-mono" />
                                <Button v-if="form.accent" type="button" size="icon-sm" variant="ghost" aria-label="Use the automatic colour" title="Automatic" @click="form.accent = ''"><RotateCcw /></Button>
                            </div>
                        </div>
                    </section>

                    <section class="space-y-5 border-t pt-8">
                        <h2 class="text-xl">Technical</h2>
                        <div class="space-y-1.5">
                            <Label for="game-path">Page that starts the game</Label>
                            <div class="flex items-center gap-2">
                                <span class="truncate text-sm text-muted-foreground max-sm:hidden">{{ app.baseUrl }}</span>
                                <Input id="game-path" v-model="form.playPath" placeholder="/" maxlength="500" class="font-mono sm:flex-1" required />
                            </div>
                        </div>
                        <div v-if="levels.length" class="space-y-2">
                            <p class="text-sm font-medium">Star levels</p>
                            <ol class="divide-y rounded-xl border bg-card text-sm">
                                <li v-for="l in levels" :key="l.key" class="flex items-baseline gap-3 px-4 py-2.5">
                                    <span class="tabular shrink-0 text-star">★{{ l.position }}</span>
                                    <span class="min-w-0 flex-1"><span class="font-semibold">{{ l.name }}</span> <span class="text-muted-foreground">{{ l.description }}</span></span>
                                    <span class="shrink-0 text-xs text-muted-foreground">{{ l.holders }} {{ l.holders === 1 ? 'player' : 'players' }}</span>
                                </li>
                            </ol>
                            <p class="text-xs text-muted-foreground">Star levels come from the game itself. Change them in its manifest.</p>
                        </div>
                    </section>
                </form>

                <aside class="space-y-5 lg:sticky lg:top-20">
                    <div class="rounded-2xl border bg-card p-4">
                        <label class="flex cursor-pointer items-center justify-between gap-3">
                            <span class="font-semibold">Public</span>
                            <Switch
                                :model-value="game.visibility === 'public'"
                                :disabled="busy"
                                @update:model-value="updateGame(game.slug, { visibility: $event ? 'public' : 'draft' })"
                            />
                        </label>
                        <p class="mt-1 text-sm text-muted-foreground">{{ GAME_STATUS[status].help }}</p>
                    </div>
                    <div v-if="preview" class="rounded-2xl border bg-card p-4">
                        <PnxGameCard :key="`${icon}|${form.cover}`" :game="preview" editing />
                    </div>
                    <div class="space-y-2 max-lg:hidden">
                        <Button type="submit" form="game-form" variant="chunky" class="w-full" :disabled="busy || !dirty">{{ dirty ? 'Save changes' : 'Saved' }}</Button>
                        <Button v-if="dirty" variant="ghost" class="w-full" @click="reset">Undo changes</Button>
                        <p class="text-xs text-muted-foreground">What you save here stays, also when the game restarts. It only changes if the game's manifest changes.</p>
                    </div>
                </aside>
            </div>

            <!-- Phones: the save bar follows the form, above the tab bar. -->
            <div v-if="dirty" class="sticky bottom-[calc(4.25rem+env(safe-area-inset-bottom))] z-30 flex gap-2 rounded-2xl border bg-card p-2.5 shadow-lg md:bottom-4 lg:hidden">
                <Button variant="ghost" @click="reset">Undo</Button>
                <Button type="submit" form="game-form" variant="chunky" class="flex-1" :disabled="busy">Save changes</Button>
            </div>
        </template>
    </div>
</template>
