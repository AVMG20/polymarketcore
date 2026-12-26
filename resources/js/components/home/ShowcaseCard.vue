<script setup lang="ts">
import { useElementHover } from '@vueuse/core'
import type { ShowcaseGame } from '#shared/types/api'

/** A game for signed-out visitors: the games grid's card without players and stars. */
const props = defineProps<{ game: ShowcaseGame, large?: boolean }>()
const accent = computed(() => gameAccent(props.game))
const card = ref<HTMLElement | null>(null)
const hovered = useElementHover(card, { delayEnter: 250 })
</script>

<template>
    <article ref="card" class="group relative flex h-full flex-col gap-3">
        <PnxGameBanner
            :cover="game.cover"
            :video="game.video"
            :accent="accent"
            :active="hovered"
            class="aspect-video rounded-xl outline-1 -outline-offset-1 outline-foreground/10 transition-shadow duration-200 group-hover:shadow-[0_0_0_2px_var(--background),0_0_0_4px_var(--primary)] group-has-[a:focus-visible]:shadow-[0_0_0_2px_var(--background),0_0_0_4px_var(--primary)] sm:rounded-2xl"
            :class="large ? 'lg:aspect-auto lg:min-h-0 lg:flex-1' : ''"
        />
        <div class="flex items-start gap-3">
            <PnxGameIcon :icon="game.icon" :accent="accent" :name="game.name" :size="large ? 'md' : 'sm'" class="mt-0.5 max-sm:hidden" />
            <div class="min-w-0 flex-1">
                <h3 class="truncate font-display font-bold leading-snug" :class="large ? 'text-lg sm:text-2xl' : 'text-sm sm:text-lg'">
                    <Link :href="`/games/${game.slug}`" class="outline-none after:absolute after:inset-0 after:content-['']">{{ game.name }}</Link>
                </h3>
                <p v-if="game.tagline" class="line-clamp-2 text-sm leading-snug text-muted-foreground" :class="large ? '' : 'max-sm:hidden'">{{ game.tagline }}</p>
            </div>
        </div>
    </article>
</template>
