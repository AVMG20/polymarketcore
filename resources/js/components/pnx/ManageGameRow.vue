<script setup lang="ts">
import { Pencil, Play } from 'lucide-vue-next'
import { gameStatus } from '#shared/game-status'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import type { AppInfo, OwnedGame } from '#shared/types/api'

/** A game in its maker's lists: art, where it stands, this week's play, the public switch, edit and play. */
const props = defineProps<{ game: OwnedGame, app: AppInfo, busy?: boolean }>()
defineEmits<{ publish: [visible: boolean] }>()
const status = computed(() => gameStatus(props.game, props.app))
const editTo = computed(() => `/settings/developer/apps/${encodeURIComponent(props.app.id)}/games/${encodeURIComponent(props.game.slug)}`)
const levels = computed(() => props.game.stars.filter(s => !s.retired).length)
</script>

<template>
    <div class="flex flex-wrap items-center gap-x-4 gap-y-3 p-3 sm:flex-nowrap sm:p-4">
        <Link :href="editTo" tabindex="-1" aria-hidden="true" class="shrink-0">
            <PnxGameBanner :cover="game.cover" :video="game.video" :accent="gameAccent(game)" class="flex aspect-video w-24 items-center justify-center rounded-lg outline-1 -outline-offset-1 outline-foreground/10 sm:w-32">
                <PnxGameIcon v-if="!game.cover && !game.video" :icon="game.icon" :accent="gameAccent(game)" size="sm" />
            </PnxGameBanner>
        </Link>
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <Link :href="editTo" class="min-w-0 truncate font-display text-lg font-bold leading-tight hover:underline">{{ game.name }}</Link>
                <PnxStatusPill :status="status" />
            </div>
            <p class="truncate text-sm text-muted-foreground max-sm:hidden">{{ game.tagline ?? 'No tagline yet' }}</p>
            <p class="text-xs text-muted-foreground">
                <template v-if="game.weekPlayers">{{ game.weekPlayers }} {{ game.weekPlayers === 1 ? 'player' : 'players' }}, {{ formatDuration(game.weekSeconds) }} this week</template>
                <template v-else>Not played this week</template>
                <template v-if="levels"> · {{ levels }} {{ levels === 1 ? 'star level' : 'star levels' }}</template>
                <template v-if="game.openFeedback && app.status === 'active'"> · <Link :href="`/games/${game.slug}/feedback`" class="font-medium text-primary hover:underline">{{ game.openFeedback }} open feedback</Link></template>
            </p>
        </div>
        <div class="flex items-center gap-2 max-sm:w-full">
            <label class="mr-auto flex cursor-pointer items-center gap-2 text-sm text-muted-foreground sm:mr-2">
                <Switch :model-value="game.visibility === 'public'" :disabled="busy" :aria-label="`${game.name} is public`" @update:model-value="$emit('publish', $event)" />
                <span class="w-12">{{ game.visibility === 'public' ? 'Public' : 'Hidden' }}</span>
            </label>
            <Button v-if="app.status === 'active'" size="icon-sm" variant="ghost" as-child>
                <Link :href="`/play/${game.slug}`" :aria-label="`Play ${game.name}`" title="Play"><Play /></Link>
            </Button>
            <Button size="sm" variant="outline" as-child><Link :href="editTo"><Pencil /> Edit</Link></Button>
        </div>
    </div>
</template>
