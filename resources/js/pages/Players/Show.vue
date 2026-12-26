<script setup lang="ts">
import { Gamepad2, TriangleAlert, UserX } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'


const props = defineProps<{ id: string }>()
const id = computed(() => props.id)
const { data, pending, error, refresh } = usePlayerProfile(id)
const { me } = useMe()

const player = computed(() => data.value?.player ?? null)
const notFound = computed(() => apiErrorStatus(error.value) === 404)
const isMe = computed(() => me.value?.id === id.value)
const joined = computed(() => player.value ? new Date(player.value.joinedAt).toLocaleDateString('en', { month: 'short', year: 'numeric' }) : '')

</script>

<template>
    <div class="space-y-6">
        <div v-if="pending && !player" class="space-y-4" aria-hidden="true">
            <Skeleton class="h-40 rounded-3xl" />
            <Skeleton class="h-24 rounded-2xl" />
            <Skeleton class="h-24 rounded-2xl" />
        </div>
        <PnxStateBlock v-else-if="notFound" :icon="UserX" title="Player not found">
            <Button variant="outline" as-child><Link href="/leaderboard">Leaderboard</Link></Button>
        </PnxStateBlock>
        <PnxStateBlock v-else-if="error || !player" :icon="TriangleAlert" tone="error" title="Couldn't load this profile">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>

        <template v-else>
            <Card class="gap-5">
                <CardContent class="space-y-5">
                    <div class="flex items-center gap-4">
                        <PnxPlayerAvatar :name="player.name" :image="player.image" :emblem="player.emblem" :prestige="player.prestige" class="size-16 text-2xl" />
                        <div class="min-w-0 flex-1">
                            <div class="flex min-w-0 items-center gap-2">
                                <h1 class="truncate text-2xl sm:text-3xl">{{ player.name }}</h1>
                                <PnxPrestigeBadge :prestige="player.prestige" size="md" />
                            </div>
                            <p class="text-sm text-muted-foreground">
                                <template v-if="player.rank">Rank <span class="tabular font-semibold text-foreground">#{{ player.rank }}</span> · </template>Joined {{ joined }}
                            </p>
                        </div>
                        <span class="hidden sm:block"><PnxStarChip :count="player.stars" size="lg" /></span>
                    </div>
                    <span class="sm:hidden"><PnxStarChip :count="player.stars" size="lg" /></span>
                    <PnxTitleProgress :title="player.title" :stars="player.stars" :next="player.nextTitle" />
                    <Button v-if="isMe" variant="outline" size="sm" as-child><Link href="/settings">Edit profile</Link></Button>
                </CardContent>
            </Card>

            <div class="grid gap-6 lg:grid-cols-3">
                <div class="space-y-6 lg:col-span-2">
                    <section class="space-y-3">
                        <h2 class="text-xl">Stars</h2>
                        <PnxStateBlock v-if="data!.tracks.length === 0" :icon="Gamepad2" title="No stars yet">
                            <Button v-if="isMe" variant="chunky" as-child><Link href="/games">Pick a game</Link></Button>
                        </PnxStateBlock>
                        <ul v-else class="grid gap-3 sm:grid-cols-2">
                            <li v-for="t in data!.tracks" :key="t.game">
                                <Link :href="`/games/${t.game}`" class="block h-full rounded-2xl border bg-card p-4 outline-none transition-colors hover:bg-accent/40 focus-visible:ring-3 focus-visible:ring-ring/50">
                                    <div class="flex items-center gap-3">
                                        <PnxGameIcon :icon="t.icon" :accent="gameAccent(t)" :name="t.name" size="sm" />
                                        <div class="min-w-0 flex-1">
                                            <p class="truncate font-display font-bold leading-tight">{{ t.name }}</p>
                                            <p class="tabular text-xs text-muted-foreground">
                                                ★{{ t.stars }}/{{ t.maxStars }}<template v-if="t.best > t.stars"> · best ★{{ t.best }}</template>
                                            </p>
                                        </div>
                                        <Badge v-if="t.retired" variant="outline">retired</Badge>
                                        <Badge v-else-if="!t.counts" variant="secondary">doesn't count</Badge>
                                    </div>
                                    <div class="mt-3"><PnxStarTrack :levels="t.levels" :stars="t.stars" :best="t.best" /></div>
                                </Link>
                            </li>
                        </ul>
                    </section>

                    <section v-if="data!.games.length" class="space-y-3">
                        <h2 class="text-xl">Games</h2>
                        <ul class="grid grid-cols-2 gap-x-3 gap-y-6 sm:gap-x-5">
                            <li v-for="g in data!.games" :key="g.slug"><PnxGameCard :game="g" hide-maker /></li>
                        </ul>
                    </section>
                </div>
                <aside>
                    <section class="space-y-1">
                        <h2 class="text-xl">Recent</h2>
                        <ul v-if="data!.recent.length" class="divide-y">
                            <PnxFeedItem v-for="e in data!.recent" :key="e.id" :event="e" hide-player />
                        </ul>
                        <p v-else class="py-4 text-sm text-muted-foreground">Nothing yet</p>
                    </section>
                </aside>
            </div>
        </template>
    </div>
</template>
