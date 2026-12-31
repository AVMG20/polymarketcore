<script setup lang="ts">
import { MessageSquare, Users } from 'lucide-vue-next'
import type { FeedbackThread } from '#shared/types/api'

/** Feedback threads as rows: what kind, the title, who and when, how it ended, how many have it too and replied. `mine` names the game instead of the author. */
defineProps<{ threads: FeedbackThread[], mine?: boolean }>()
</script>

<template>
    <ul class="divide-y overflow-hidden rounded-2xl border bg-card">
        <li v-for="t in threads" :key="t.id">
            <Link :href="`/games/${t.game.slug}/feedback/${t.id}`" class="flex items-center gap-3 px-4 py-3 outline-none transition-colors hover:bg-accent/50 focus-visible:bg-accent">
                <span class="flex size-9 shrink-0 items-center justify-center rounded-xl" :class="feedbackKind(t.kind).tone" :title="feedbackKind(t.kind).label">
                    <component :is="feedbackKind(t.kind).icon" class="size-4" aria-hidden="true" />
                    <span class="sr-only">{{ feedbackKind(t.kind).label }}</span>
                </span>
                <span class="min-w-0 flex-1">
                    <span class="line-clamp-2 font-semibold leading-tight wrap-anywhere">{{ t.title }}</span>
                    <span class="mt-0.5 block truncate text-xs text-muted-foreground">{{ mine ? t.game.name : t.author.name }}, {{ timeAgo(t.createdAt) }}</span>
                </span>
                <span v-if="t.meToos" class="tabular flex shrink-0 items-center gap-1 text-xs text-muted-foreground" :title="`${t.meToos} more with this bug`">
                    <Users class="size-3.5" aria-hidden="true" />{{ t.meToos }}
                </span>
                <span v-if="t.replies" class="tabular flex shrink-0 items-center gap-1 text-xs text-muted-foreground" :title="`${t.replies} ${t.replies === 1 ? 'reply' : 'replies'}`">
                    <MessageSquare class="size-3.5" aria-hidden="true" />{{ t.replies }}
                </span>
                <PnxFeedbackStatus v-if="mine || t.outcome" :thread="t" />
            </Link>
        </li>
    </ul>
</template>
