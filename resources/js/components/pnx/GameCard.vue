<script setup lang="ts">
import { useElementHover } from '@vueuse/core'
import { Info } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { gameStatus } from '#shared/game-status'
import type { GameSummary } from '#shared/types/api'

/**
 * A tile in the games grid: clicking it plays the game; the info button opens its page (stars, top players).
 * `editing` (reordering, previews): the links go inert and hover effects stop.
 */
const props = defineProps<{ game: GameSummary, hideMaker?: boolean, editing?: boolean }>()
const accent = computed(() => gameAccent(props.game))
const card = ref<HTMLElement | null>(null)
const hovered = useElementHover(card, { delayEnter: 250 })
const status = computed(() => gameStatus(props.game, props.game.app))
const { loggedIn } = useMe()
const { counts } = usePresence()
const live = computed(() => counts.value[props.game.slug] ?? 0)
const playTo = computed(() => (loggedIn.value ? `/play/${props.game.slug}` : withRedirect('/login', `/play/${props.game.slug}`)))
const isNew = computed(() => status.value === 'live' && Date.now() - Date.parse(props.game.createdAt) < 7 * 86_400_000)
</script>

<template>
    <article ref="card" class="group relative flex flex-col gap-3">
        <PnxGameBanner
            :cover="game.cover"
            :video="game.video"
            :accent="accent"
            :active="hovered && !editing"
            class="aspect-video rounded-xl outline-1 -outline-offset-1 outline-foreground/10 transition-shadow duration-200 sm:rounded-2xl"
            :class="editing ? '' : 'group-hover:shadow-[0_0_0_2px_var(--background),0_0_0_4px_var(--primary)] group-has-[a:focus-visible]:shadow-[0_0_0_2px_var(--background),0_0_0_4px_var(--primary)]'"
        >
            <div class="absolute inset-x-2 bottom-2 flex flex-wrap items-end gap-1.5 sm:inset-x-2.5 sm:bottom-2.5">
                <PnxStatusPill v-if="status !== 'live'" :status="status" class="bg-background/90! backdrop-blur" />
                <PnxHotBadge v-else-if="game.hot" />
                <Badge v-else-if="isNew" class="border-transparent shadow-sm">New</Badge>
                <Badge v-if="live" variant="outline" class="gap-1.5 border-transparent ml-auto bg-background/85 backdrop-blur" :title="`${live} playing now`">
                    <span class="size-1.5 rounded-full bg-success motion-safe:animate-pulse" aria-hidden="true" />{{ live }} playing
                </Badge>
            </div>
        </PnxGameBanner>
        <!-- Not positioned, so the title link's stretched ::after covers the whole card, banner included. -->
        <div class="flex items-start gap-3">
            <PnxGameIcon :icon="game.icon" :accent="accent" :name="game.name" size="sm" class="mt-0.5 max-sm:hidden" />
            <div class="min-w-0 flex-1">
                <h3 class="truncate font-display text-sm font-bold leading-snug sm:text-lg">
                    <Link
                        :href="playTo"
                        class="outline-none after:absolute after:inset-0 after:content-['']"
                        :class="editing ? 'pointer-events-none' : ''"
                        :tabindex="editing ? -1 : undefined"
                        :aria-label="`Play ${game.name}`"
                    >{{ game.name }}</Link>
                </h3>
                <p v-if="game.tagline" class="line-clamp-2 text-sm leading-snug text-muted-foreground max-sm:hidden">{{ game.tagline }}</p>
                <p class="mt-1 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                    <span v-if="!hideMaker" class="max-w-40 truncate max-sm:hidden">by {{ game.app.owner?.name ?? game.app.name }}</span>
                    <span v-if="game.offline && status === 'live'" title="The game's server hasn't been seen for a day">Might be offline</span>
                    <span v-else-if="game.weekPlayers">{{ game.weekPlayers }} {{ game.weekPlayers === 1 ? 'player' : 'players' }}<span class="max-sm:hidden"> this week</span></span>
                    <span v-if="game.maxStars > 0 && loggedIn" class="tabular inline-flex items-center gap-1" :title="`Your level: ${game.me?.stars ?? 0} of ${game.maxStars}`">
                        <PnxStarGlyph class="size-3" :class="game.me?.stars ? 'text-star' : 'opacity-50'" />{{ game.me?.stars ?? 0 }}/{{ game.maxStars }}
                    </span>
                </p>
            </div>
            <Link
                v-if="!editing"
                :href="`/games/${game.slug}`"
                class="relative z-10 -mr-1 flex size-8 shrink-0 items-center justify-center rounded-full text-muted-foreground outline-none transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
                :aria-label="`About ${game.name}`"
                title="Levels, top players and more"
            ><Info class="size-4" /></Link>
        </div>
    </article>
</template>
