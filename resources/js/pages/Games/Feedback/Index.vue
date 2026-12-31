<script setup lang="ts">
import { ArrowLeft, Gamepad2, MessageSquarePlus, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import type { FeedbackStatus } from '#shared/types/api'

const props = defineProps<{ slug: string }>()
const query = useQuery()
const status = computed<FeedbackStatus>({
    get: () => (query.get('status') === 'closed' ? 'closed' : 'open'),
    set: value => query.set({ status: value === 'closed' ? 'closed' : undefined })
})
const { data, threads, pending, error, refresh, hasMore, loadingMore, more } = useFeedbackList(() => props.slug, status)
const { data: open } = useFeedbackList(() => props.slug)

/** The other tab's list knows the game and the counts while this one loads. */
const known = computed(() => data.value ?? open.value)
const tabs = computed(() => [
    { value: 'open' as const, label: `Open ${known.value?.open ?? ''}`.trim() },
    { value: 'closed' as const, label: `Closed ${known.value?.closed ?? ''}`.trim() }
])
const notFound = computed(() => apiErrorStatus(error.value) === 404)
const giving = ref(false)
</script>

<template>
    <div class="mx-auto max-w-3xl space-y-6">
        <PnxStateBlock v-if="notFound" :icon="Gamepad2" title="Game not found">
            <Button variant="outline" as-child><Link href="/games">All games</Link></Button>
        </PnxStateBlock>
        <template v-else>
            <Link :href="`/games/${slug}`" class="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground">
                <ArrowLeft class="size-4" aria-hidden="true" /> {{ known?.game.name ?? 'Game' }}
            </Link>
            <header class="flex flex-wrap items-center gap-3">
                <h1 class="text-3xl">Feedback</h1>
                <PnxSegmented v-model="status" :options="tabs" label="Which feedback" />
                <Button v-if="known" variant="chunky" class="max-sm:w-full sm:ml-auto" @click="giving = true"><MessageSquarePlus /> Give feedback</Button>
            </header>

            <div v-if="pending && !data" class="space-y-2" aria-hidden="true">
                <Skeleton v-for="i in 4" :key="i" class="h-16 rounded-2xl" />
            </div>
            <PnxStateBlock v-else-if="!data" :icon="TriangleAlert" tone="error" title="Couldn't load the feedback">
                <Button variant="outline" @click="refresh()">Try again</Button>
            </PnxStateBlock>
            <PnxStateBlock v-else-if="!threads.length" :title="status === 'open' ? 'No open feedback' : 'Nothing closed yet'" :text="status === 'open' ? 'Found a bug or have an idea? Tell the maker.' : undefined" />
            <template v-else>
                <PnxFeedbackList :slug="slug" :threads="threads" />
                <Button v-if="hasMore" variant="outline" class="w-full" :disabled="loadingMore" @click="more()">Show more</Button>
            </template>

            <PnxFeedbackDialog v-if="known" v-model:open="giving" :slug="slug" :game-name="known.game.name" @sent="router.visit(`/games/${slug}/feedback/${$event.post.id}`)" />
        </template>
    </div>
</template>
