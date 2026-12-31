<script setup lang="ts">
import { MessageSquarePlus } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

/** The feedback section of a game's page: its newest open threads and the way in to all of them. */
const SHOWN = 5

const props = defineProps<{ slug: string }>()
const { data, threads, error, refresh } = useFeedbackList(() => props.slug)
const total = computed(() => (data.value ? data.value.open + data.value.closed : 0))
const giving = ref(false)
</script>

<template>
    <section class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-xl">Feedback</h2>
            <Button v-if="data" size="sm" variant="outline" @click="giving = true"><MessageSquarePlus /> Give feedback</Button>
        </div>
        <PnxStateBlock v-if="error && !data" tone="error" title="Couldn't load the feedback">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>
        <template v-else-if="data">
            <PnxFeedbackList v-if="threads.length" :slug="slug" :threads="threads.slice(0, SHOWN)" />
            <PnxStateBlock v-else title="No open feedback" text="Found a bug or have an idea? Tell the maker." />
            <Link v-if="total > Math.min(threads.length, SHOWN)" :href="`/games/${slug}/feedback`" class="inline-block text-sm font-medium text-primary hover:underline">All feedback ({{ total }})</Link>
            <PnxFeedbackDialog v-model:open="giving" :slug="slug" :game-name="data.game.name" @sent="router.visit(`/games/${slug}/feedback/${$event.post.id}`)" />
        </template>
    </section>
</template>
