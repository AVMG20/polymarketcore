<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import type { FeedbackKind, FeedbackOutcome } from '#shared/types/api'

/** How the maker closes a thread: what came of it, and a note for whoever reported it. */
const props = defineProps<{ kind: FeedbackKind, busy?: boolean }>()
const emit = defineEmits<{ close: [how: { outcome: FeedbackOutcome, note: string }] }>()
const open = defineModel<boolean>('open', { required: true })

const outcome = ref<FeedbackOutcome>('resolved')
const note = ref('')
const options = computed(() => (['resolved', 'declined'] as const).map(value => ({ value, label: FEEDBACK_OUTCOMES[props.kind][value], icon: feedbackStatus({ kind: props.kind, open: false, outcome: value }).icon })))
</script>

<template>
    <Dialog v-model:open="open">
        <DialogContent class="max-h-[90dvh] overflow-y-auto">
            <DialogHeader>
                <DialogTitle>Close this feedback</DialogTitle>
                <DialogDescription>Whoever reported it gets a notification.</DialogDescription>
            </DialogHeader>
            <form class="space-y-5" @submit.prevent="emit('close', { outcome, note: note.trim() })">
                <PnxSegmented v-model="outcome" :options="options" label="How it ended" />
                <div class="space-y-1.5">
                    <Label for="feedback-note">Note <span class="font-normal text-muted-foreground">(optional)</span></Label>
                    <Textarea id="feedback-note" v-model="note" rows="3" maxlength="1000" :placeholder="outcome === 'resolved' ? 'What changed?' : 'Why not?'" />
                </div>
                <Button type="submit" variant="chunky" class="w-full" :disabled="busy">Close feedback</Button>
            </form>
        </DialogContent>
    </Dialog>
</template>
