<script setup lang="ts">
import { useElementHover } from '@vueuse/core'
import type { ShowcaseGame } from '#shared/types/api'

const props = defineProps<{ game: ShowcaseGame }>()
const accent = computed(() => gameAccent(props.game))
const card = ref<HTMLElement | null>(null)
const hovered = useElementHover(card, { delayEnter: 250 })
</script>

<template>
    <article
        ref="card"
        class="spring group relative h-full overflow-hidden rounded-2xl border bg-card has-[a:focus-visible]:ring-3 has-[a:focus-visible]:ring-ring/50 dark:shadow-[0_1px_0_oklch(1_0_0/0.05)_inset] hover:-translate-y-1 hover:border-[color-mix(in_oklab,var(--accent-c)_50%,var(--border))]"
        :style="{ '--accent-c': accent }"
    >
        <PnxGameBanner :cover="game.cover" :video="game.video" :accent="accent" :active="hovered" class="aspect-[2/1]" />
        <div class="-mt-7 flex flex-col px-4 pb-4">
            <PnxGameIcon :icon="game.icon" :accent="accent" :name="game.name" class="relative ring-4 ring-card" />
            <h3 class="mt-2.5 truncate font-display text-lg font-bold leading-tight">
                <Link :href="`/games/${game.slug}`" class="outline-none after:absolute after:inset-0 after:content-['']">{{ game.name }}</Link>
            </h3>
            <p v-if="game.tagline" class="mt-1 line-clamp-2 text-sm leading-snug text-muted-foreground">{{ game.tagline }}</p>
        </div>
    </article>
</template>
