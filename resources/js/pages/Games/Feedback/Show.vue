<script setup lang="ts">
import { ArrowLeft, CircleCheck, MessageSquare, RotateCcw, TriangleAlert, Users } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import type { FeedbackOutcome } from '#shared/types/api'

const props = defineProps<{ slug: string, id: string }>()
const { data: thread, pending, error, refresh, busy, reply, removeReply, close, reopen, setMeToo, remove } = useFeedbackThread(() => props.slug, () => props.id)
const notFound = computed(() => apiErrorStatus(error.value) === 404)
const kind = computed(() => feedbackKind(thread.value?.kind ?? 'other'))
const listPath = computed(() => `/games/${props.slug}/feedback`)

const text = ref('')
async function send() {
    if (await reply(text.value.trim())) text.value = ''
}

/** The maker says how it ended; an author just closes their own. */
const closing = ref(false)
async function closeWith(how: { outcome: FeedbackOutcome, note: string }) {
    if (await close(how)) closing.value = false
}
const { me } = useMe()
/** Reopening your own bug after a fix tells the maker it still happens. */
const stillBroken = computed(() => thread.value?.kind === 'bug' && thread.value.closing?.outcome === 'resolved' && thread.value.post.author.id === me.value?.id)

/** What the confirm dialog is about to delete: the thread, or a reply by id. */
const deleting = ref<string | null>(null)
const deletingThread = computed(() => deleting.value === props.id)
const confirmOpen = computed({ get: () => !!deleting.value, set: (open: boolean) => { if (!open) deleting.value = null } })
async function confirmDelete() {
    const target = deleting.value
    if (!target) return
    if (target !== props.id) await removeReply(target)
    else if (await remove()) router.visit(listPath.value, { replace: true })
    deleting.value = null
}
</script>

<template>
    <div class="mx-auto max-w-3xl space-y-6">
        <Link :href="listPath" class="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground">
            <ArrowLeft class="size-4" aria-hidden="true" /> {{ thread ? `${thread.game.name} feedback` : 'Feedback' }}
        </Link>

        <Skeleton v-if="pending && !thread" class="h-64 rounded-2xl" aria-hidden="true" />
        <PnxStateBlock v-else-if="notFound" :icon="MessageSquare" title="Feedback not found" text="It may have been deleted." />
        <PnxStateBlock v-else-if="!thread" :icon="TriangleAlert" tone="error" title="Couldn't load this feedback">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>

        <template v-else>
            <header class="space-y-3">
                <h1 class="text-3xl wrap-anywhere">{{ thread.title }}</h1>
                <div class="flex flex-wrap items-center gap-2">
                    <span class="inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold" :class="kind.tone">
                        <component :is="kind.icon" class="size-3.5" aria-hidden="true" />{{ kind.label }}
                    </span>
                    <PnxFeedbackStatus :thread="{ kind: thread.kind, open: thread.open, outcome: thread.closing?.outcome ?? null }" />
                    <Button v-if="thread.canMeToo" size="sm" :variant="thread.meToo ? 'secondary' : 'outline'" class="ml-auto" :aria-pressed="thread.meToo" :disabled="busy" title="You get a notification when it's fixed" @click="setMeToo(!thread.meToo)">
                        <Users /> I have this too <span v-if="thread.meToos" class="tabular">{{ thread.meToos }}</span>
                    </Button>
                    <span v-else-if="thread.meToos" class="inline-flex items-center gap-1.5 text-sm text-muted-foreground">
                        <Users class="size-4" aria-hidden="true" /> {{ thread.meToos }} more {{ thread.meToos === 1 ? 'player has' : 'players have' }} this
                    </span>
                </div>
            </header>

            <section v-if="thread.closing" class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-2xl px-4 py-3" :class="thread.closing.outcome === 'resolved' ? 'bg-success/10' : 'bg-muted/60'" aria-label="How it ended">
                <div class="min-w-0 flex-1 basis-60 text-sm">
                    <p class="text-muted-foreground">
                        <span class="font-semibold text-foreground">{{ feedbackStatus({ kind: thread.kind, open: false, outcome: thread.closing.outcome }).label }}</span>
                        <template v-if="thread.closing.by"> by {{ thread.closing.by.name }}</template>, {{ timeAgo(thread.closing.at) }}
                    </p>
                    <p v-if="thread.closing.note" class="mt-1 whitespace-pre-line leading-relaxed wrap-anywhere">{{ thread.closing.note }}</p>
                </div>
                <Button v-if="thread.canClose" size="sm" variant="outline" :disabled="busy" @click="reopen()"><RotateCcw /> {{ stillBroken ? 'Still broken' : 'Reopen' }}</Button>
            </section>

            <PnxFeedbackPost :post="thread.post" @remove="deleting = thread.post.id" />
            <PnxFeedbackPost v-for="r in thread.replies" :key="r.id" :post="r" @remove="deleting = r.id" />

            <form class="space-y-3 border-t pt-6" @submit.prevent="send">
                <Label for="feedback-reply">Reply</Label>
                <Textarea id="feedback-reply" v-model="text" rows="4" maxlength="5000" required />
                <div class="flex flex-wrap justify-end gap-2">
                    <Button v-if="thread.canClose && thread.open" type="button" variant="outline" :disabled="busy" @click="thread.canResolve ? closing = true : close()"><CircleCheck /> Close</Button>
                    <Button type="submit" variant="chunky" :disabled="busy || !text.trim()">Reply</Button>
                </div>
            </form>

            <PnxCloseFeedbackDialog v-model:open="closing" :kind="thread.kind" :busy="busy" @close="closeWith" />
        </template>

        <PnxConfirmDialog
            v-model:open="confirmOpen"
            :title="deletingThread ? 'Delete this feedback?' : 'Delete this reply?'"
            :text="deletingThread && thread?.replies.length ? 'Its replies go with it. This can\'t be undone.' : 'This can\'t be undone.'"
            action="Delete"
            :busy="busy"
            @confirm="confirmDelete"
        />
    </div>
</template>
