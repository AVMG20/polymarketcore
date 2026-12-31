<script setup lang="ts">
import type { FeedbackKind, FeedbackOutcome } from '#shared/types/api'

/** Where a feedback thread stands: open, or how it ended. */
const props = defineProps<{ thread: { kind: FeedbackKind, open: boolean, outcome: FeedbackOutcome | null } }>()
const status = computed(() => feedbackStatus(props.thread))
</script>

<template>
    <span class="inline-flex h-6 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-xs font-semibold" :class="status.tone">
        <component :is="status.icon" class="size-3.5" aria-hidden="true" />{{ status.label }}
    </span>
</template>
