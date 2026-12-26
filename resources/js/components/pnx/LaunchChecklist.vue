<script setup lang="ts">
import { Check } from 'lucide-vue-next'
import type { AppInfo, OwnedGame } from '#shared/types/api'

/** What stands between an app and its games being listed for everyone. The first open step says what to do. */
const props = defineProps<{ app: AppInfo, games: OwnedGame[] }>()

const steps = computed(() => {
    const active = props.games.filter(g => !g.retired)
    const list = [
        { done: !!props.app.lastSeenAt, label: 'Connected', todo: "Your game's server hasn't called Polynux yet. It needs the API key (PNX_APP_KEY)." },
        { done: active.length > 0, label: 'Game added', todo: 'The server lists its games by sending a manifest when it starts. The agent guide shows how.' },
        { done: active.some(g => g.visibility === 'public'), label: 'Public', todo: 'Your games are hidden. Switch one to public below.' },
        { done: props.app.verified, label: 'Verified', todo: 'An admin plays it and verifies the app. You have nothing left to do; until then only you and admins see it.' }
    ]
    return list
})
const current = computed(() => steps.value.findIndex(s => !s.done))
</script>

<template>
    <section class="space-y-4 rounded-2xl border bg-card p-4 sm:p-5" aria-label="Steps until everyone can play">
        <ol class="grid grid-cols-4 gap-2">
            <li v-for="(s, i) in steps" :key="s.label" class="space-y-2" :aria-current="i === current ? 'step' : undefined">
                <span class="block h-1.5 rounded-full" :class="s.done ? 'bg-success' : i === current ? 'bg-star' : 'bg-muted'" />
                <span class="flex items-center gap-1 text-xs font-semibold sm:text-sm" :class="s.done || i === current ? '' : 'text-muted-foreground'">
                    <Check v-if="s.done" class="size-3.5 shrink-0 text-success" aria-label="Done" />{{ s.label }}
                </span>
            </li>
        </ol>
        <p v-if="current >= 0" class="text-sm text-muted-foreground">{{ steps[current]!.todo }}</p>
    </section>
</template>
