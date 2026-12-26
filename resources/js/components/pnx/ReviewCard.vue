<script setup lang="ts">
import { Code, ExternalLink, Play } from 'lucide-vue-next'
import { gameStatus } from '#shared/game-status'
import { Button } from '@/components/ui/button'
import type { AppWithGames } from '#shared/types/api'

/** An unverified app in the admins' review queue: who made it, its games to try, what looks off, and verify. */
const props = defineProps<{ app: AppWithGames, busy: boolean }>()
defineEmits<{ verify: [], disable: [] }>()

const games = computed(() => props.app.gameList.filter(g => !g.retired))
const lead = computed(() => games.value[0]!)
const hidden = computed(() => games.value.filter(g => g.visibility === 'draft').length)
const DAY = 86_400_000
const warnings = computed(() => {
    const out: string[] = []
    if (!props.app.lastSeenAt) out.push('Its server never connected')
    else if (Date.now() - Date.parse(props.app.lastSeenAt) > DAY) out.push(`Not seen since ${timeAgo(props.app.lastSeenAt)}`)
    if (hidden.value) out.push(hidden.value === games.value.length ? 'The maker keeps it hidden' : `${hidden.value} of its games ${hidden.value === 1 ? 'is' : 'are'} hidden by the maker`)
    if (games.value.some(g => !g.cover && !g.video)) out.push('No cover image')
    if (games.value.some(g => !g.tagline)) out.push('No tagline')
    return out
})
</script>

<template>
    <article class="flex flex-col overflow-hidden rounded-2xl border bg-card md:flex-row">
        <PnxGameBanner :cover="lead.cover" :video="lead.video" :accent="gameAccent(lead)" class="flex aspect-video shrink-0 items-center justify-center md:aspect-auto md:w-72">
            <PnxGameIcon v-if="!lead.cover && !lead.video" :icon="lead.icon" :accent="gameAccent(lead)" size="lg" />
        </PnxGameBanner>
        <div class="flex min-w-0 flex-1 flex-col gap-4 p-4 sm:p-5">
            <ul class="space-y-3">
                <li v-for="g in games" :key="g.slug" class="flex items-center gap-3">
                    <PnxGameIcon :icon="g.icon" :accent="gameAccent(g)" :name="g.name" />
                    <div class="min-w-0 flex-1">
                        <p class="flex items-center gap-2">
                            <Link :href="`/games/${g.slug}`" class="truncate font-display text-lg font-bold leading-tight hover:underline">{{ g.name }}</Link>
                            <PnxStatusPill v-if="gameStatus(g, app) === 'draft'" status="draft" />
                        </p>
                        <p v-if="g.tagline" class="truncate text-sm text-muted-foreground">{{ g.tagline }}</p>
                    </div>
                    <Button size="sm" variant="outline" as-child><Link :href="`/play/${g.slug}`"><Play /> Try it</Link></Button>
                </li>
            </ul>

            <p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                <span>By <Link v-if="app.owner" :href="`/players/${app.owner.id}`" class="font-medium text-foreground hover:underline">{{ app.owner.name }}</Link><template v-else>nobody</template>, {{ timeAgo(app.createdAt) }}</span>
                <a :href="app.baseUrl" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex min-w-0 items-center gap-1 hover:text-foreground"><ExternalLink class="size-3.5 shrink-0" aria-hidden="true" /><span class="truncate">{{ app.baseUrl.replace(/^https?:\/\//, '') }}</span></a>
                <a v-if="app.repoUrl" :href="app.repoUrl" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex items-center gap-1 hover:text-foreground"><Code class="size-3.5" aria-hidden="true" />Code</a>
            </p>

            <div class="mt-auto flex flex-wrap items-center gap-2 border-t pt-4">
                <p class="mr-auto text-sm max-sm:w-full" :class="warnings.length ? 'text-foreground' : 'text-muted-foreground'">{{ warnings.length ? `${warnings.join('. ')}.` : 'Connected and ready.' }}</p>
                <Button size="sm" variant="ghost" as-child><Link :href="`/settings/developer/apps/${encodeURIComponent(app.id)}`">Manage</Link></Button>
                <Button size="sm" variant="ghost" class="text-destructive hover:text-destructive" :disabled="busy" @click="$emit('disable')">Disable</Button>
                <Button size="sm" variant="chunky" :disabled="busy" @click="$emit('verify')">Verify</Button>
            </div>
        </div>
    </article>
</template>
