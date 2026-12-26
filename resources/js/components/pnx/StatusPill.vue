<script setup lang="ts">
import { GAME_STATUS, type GameStatus } from '#shared/game-status'

/** Where a game stands: live, in review, draft, off or retired. The tooltip says who sees it. */
defineProps<{ status: GameStatus }>()

const TONES: Record<GameStatus, string> = {
    live: 'bg-success/12 text-success [&>i]:bg-success',
    review: 'bg-star/15 text-foreground [&>i]:bg-star',
    draft: 'bg-muted text-muted-foreground [&>i]:bg-muted-foreground',
    off: 'bg-destructive/12 text-destructive [&>i]:bg-destructive',
    retired: 'bg-muted text-muted-foreground [&>i]:bg-muted-foreground/50'
}
</script>

<template>
    <span
        class="inline-flex h-6 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-xs font-semibold"
        :class="TONES[status]"
        :title="GAME_STATUS[status].help"
    ><i class="size-1.5 rounded-full" aria-hidden="true" />{{ GAME_STATUS[status].label }}</span>
</template>
