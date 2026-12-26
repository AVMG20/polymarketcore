<script setup lang="ts">
import { Check, Copy, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { DAILY_GEMS, MAX_STARS_PER_GAME, STARTER_GEMS } from '#shared/economy'

const { markdown, pending, error, refresh, copied, copy } = useDeveloperGuide()
const { loggedIn } = useMe()
</script>

<script lang="ts">
const FACTS = [
    { title: 'It has to be a web page', text: 'Any game that runs in a browser works. It stays on your own server and opens inside Polynux.' },
    { title: 'Stars are optional', text: `Reward milestones with up to ${MAX_STARS_PER_GAME} star levels. They count for the leaderboard and pay the player gems.` },
    { title: 'Gems are optional too', text: `You can charge gems for a boost or a skin, but the game must be playable without. Players start with ${STARTER_GEMS} and get ${DAILY_GEMS} a day.` },
    { title: 'An admin checks it once', text: 'Until then only you can see your game. You do not have to ask: it lands in the review list by itself.' }
]
</script>

<template>
    <div class="space-y-12">
        <header class="max-w-2xl space-y-2">
            <h1 class="text-3xl sm:text-5xl">Put your game on Polynux</h1>
            <p class="text-muted-foreground sm:text-lg">Give your coding agent one prompt. It connects the game and lists it here.</p>
            <div class="flex flex-wrap gap-3 pt-3">
                <Button variant="chunky" size="lg" as-child>
                    <Link :href="loggedIn ? '/settings/developer?add' : withRedirect('/register', '/settings/developer?add')">Add your game</Link>
                </Button>
            </div>
        </header>

        <dl class="grid gap-x-10 gap-y-6 sm:grid-cols-2">
            <div v-for="f in FACTS" :key="f.title" class="border-t pt-4">
                <dt class="font-display text-lg font-bold">{{ f.title }}</dt>
                <dd class="mt-1 text-sm text-muted-foreground">{{ f.text }}</dd>
            </div>
        </dl>

        <section class="space-y-4">
            <div class="flex flex-wrap items-end justify-between gap-3">
                <div>
                    <h2 class="text-xl">The guide your agent reads</h2>
                    <p class="text-sm text-muted-foreground">
                        Also at <a href="/developers.md" class="font-medium text-primary hover:underline">/developers.md</a>, with an
                        <a href="/api/v1/openapi.json" class="font-medium text-primary hover:underline">OpenAPI spec</a> and an
                        <a href="/developers/hello-game/server.ts" class="font-medium text-primary hover:underline">example game</a>.
                    </p>
                </div>
                <Button variant="outline" size="sm" :disabled="!markdown" @click="copy">
                    <Check v-if="copied" /><Copy v-else /> {{ copied ? 'Copied' : 'Copy' }}
                </Button>
            </div>
            <div v-if="pending && !markdown" class="space-y-2 rounded-2xl border bg-card p-5" aria-hidden="true">
                <Skeleton v-for="i in 6" :key="i" class="h-3" :style="{ width: `${95 - i * 8}%` }" />
            </div>
            <PnxStateBlock v-else-if="error && !markdown" :icon="TriangleAlert" tone="error" title="Couldn't load the guide">
                <Button variant="outline" @click="refresh()">Try again</Button>
            </PnxStateBlock>
            <pre v-else class="max-h-[32rem] overflow-auto whitespace-pre-wrap rounded-2xl border bg-card p-5 font-mono text-xs leading-relaxed" tabindex="0">{{ markdown }}</pre>
        </section>
    </div>
</template>
