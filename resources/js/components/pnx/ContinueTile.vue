<script setup lang="ts">
import { Play } from 'lucide-vue-next'
import type { GameSummary } from '#shared/types/api'

/** A game the player had open lately: one click back in. */
const props = defineProps<{ game: GameSummary }>()
const accent = computed(() => gameAccent(props.game))
</script>

<template>
    <Link
        :href="`/play/${game.slug}`"
        class="group flex min-w-0 items-center gap-3 rounded-2xl border bg-card p-2.5 outline-none transition-colors hover:border-primary/50 hover:bg-accent/40 focus-visible:ring-3 focus-visible:ring-ring/50"
    >
        <PnxGameIcon :icon="game.icon" :accent="accent" :name="game.name" />
        <span class="min-w-0 flex-1">
            <span class="block truncate font-display font-bold leading-tight">{{ game.name }}</span>
            <span class="block truncate text-xs text-muted-foreground">
                {{ timeAgo(game.playedAt!) }}<template v-if="game.maxStars"> · <span class="tabular">★{{ game.me?.stars ?? 0 }}/{{ game.maxStars }}</span></template>
            </span>
        </span>
        <Play class="mr-1.5 size-4 shrink-0 fill-current text-muted-foreground transition-colors group-hover:text-primary max-sm:hidden" aria-hidden="true" />
    </Link>
</template>
