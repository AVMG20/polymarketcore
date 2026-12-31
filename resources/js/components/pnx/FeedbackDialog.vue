<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import type { FeedbackDetailResponse, FeedbackKind } from '#shared/types/api'

/** The form that opens a feedback thread on a game. What was typed survives closing it. */
const props = defineProps<{ slug: string, gameName: string }>()
const emit = defineEmits<{ sent: [thread: FeedbackDetailResponse] }>()
const open = defineModel<boolean>('open', { required: true })

const { busy, send } = useNewFeedback(() => props.slug)
const form = reactive({ kind: 'bug' as FeedbackKind, title: '', body: '' })

async function submit() {
    const thread = await send({ kind: form.kind, title: form.title.trim(), body: form.body.trim() })
    if (!thread) return
    Object.assign(form, { title: '', body: '' })
    open.value = false
    emit('sent', thread)
}
</script>

<template>
    <Dialog v-model:open="open">
        <DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
            <DialogHeader>
                <DialogTitle>Feedback on {{ gameName }}</DialogTitle>
                <DialogDescription>The maker and other players can read it and reply.</DialogDescription>
            </DialogHeader>
            <form class="space-y-5" @submit.prevent="submit">
                <PnxSegmented v-model="form.kind" :options="FEEDBACK_KINDS" label="Kind of feedback" />
                <div class="space-y-1.5">
                    <Label for="feedback-title">Title</Label>
                    <Input id="feedback-title" v-model="form.title" maxlength="120" placeholder="In one line" autocomplete="off" required />
                </div>
                <div class="space-y-1.5">
                    <Label for="feedback-body">Details <span class="font-normal text-muted-foreground">(optional)</span></Label>
                    <Textarea id="feedback-body" v-model="form.body" rows="6" maxlength="5000" :placeholder="feedbackKind(form.kind).placeholder" />
                </div>
                <Button type="submit" variant="chunky" class="w-full" :disabled="busy || !form.title.trim()">Send feedback</Button>
            </form>
        </DialogContent>
    </Dialog>
</template>
