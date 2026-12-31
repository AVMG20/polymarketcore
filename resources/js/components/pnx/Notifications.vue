<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { Bell, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import type { AppNotification } from '#shared/types/api'

/**
 * The bell in the header: how many are unread, live, and a sheet with the list.
 * Opening it reads them. `inGame` is for the play bar: smaller, and threads
 * open in a new tab so the game keeps running.
 */
defineProps<{ inGame?: boolean }>()
const { unread, items, hasMore, loaded, pending, failed, latest, load, more, markRead } = useNotifications()
const open = ref(false)

async function readShown() {
    const newest = items.value[0]
    if (newest && unread.value) await markRead({ through: newest.id })
}
watch(open, async (isOpen) => {
    if (!isOpen) return
    await load()
    await readShown()
})
watch(latest, (n) => { if (n && open.value) void readShown() })

const TEXT: Record<AppNotification['kind'], string> = {
    feedback: 'gave feedback',
    reply: 'replied',
    closed: 'closed your feedback',
    reopened: 'reopened your feedback'
}
</script>

<template>
    <Sheet v-model:open="open">
        <SheetTrigger as-child>
            <Button variant="ghost" :size="inGame ? 'icon-sm' : 'icon'" class="relative" :aria-label="unread ? `Notifications, ${unread} unread` : 'Notifications'">
                <Bell class="size-4" />
                <span
                    v-if="unread"
                    :key="unread"
                    class="tabular absolute right-0 top-0 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold leading-none text-primary-foreground motion-safe:animate-in motion-safe:zoom-in-50"
                    aria-hidden="true"
                >{{ unread > 9 ? '9+' : unread }}</span>
            </Button>
        </SheetTrigger>
        <SheetContent class="w-full gap-0 sm:max-w-sm">
            <SheetHeader class="border-b">
                <SheetTitle class="font-display text-xl">Notifications</SheetTitle>
                <SheetDescription class="sr-only">Feedback on your games and replies to you</SheetDescription>
            </SheetHeader>
            <div class="min-h-0 flex-1 overflow-y-auto pb-[env(safe-area-inset-bottom)]">
                <div v-if="pending && !loaded" class="space-y-3 p-4" aria-hidden="true">
                    <Skeleton v-for="i in 4" :key="i" class="h-14 rounded-xl" />
                </div>
                <div v-else-if="failed && !items.length" class="p-4">
                    <PnxStateBlock :icon="TriangleAlert" tone="error" title="Couldn't load your notifications">
                        <Button variant="outline" @click="load()">Try again</Button>
                    </PnxStateBlock>
                </div>
                <div v-else-if="!items.length" class="p-4">
                    <PnxStateBlock :icon="Bell" title="Nothing yet" text="Feedback on your games and replies to you show up here." />
                </div>
                <template v-else>
                    <ul class="divide-y">
                        <li v-for="n in items" :key="n.id">
                            <component
                                :is="inGame ? 'a' : Link"
                                :href="`/games/${n.game.slug}/feedback/${n.feedbackId}`"
                                :target="inGame ? '_blank' : undefined"
                                class="flex items-start gap-3 px-4 py-3 outline-none transition-colors hover:bg-accent/50 focus-visible:bg-accent"
                                :class="n.read ? '' : 'bg-primary/8'"
                                @click="open = false"
                            >
                                <PnxPlayerAvatar :name="n.actor.name" :image="n.actor.image" :emblem="n.actor.emblem" :prestige="n.actor.prestige" class="mt-0.5 size-9" />
                                <span class="min-w-0 flex-1 text-sm leading-snug">
                                    <span class="block text-muted-foreground"><span class="font-semibold text-foreground">{{ n.actor.name }}</span> {{ TEXT[n.kind] }}</span>
                                    <span class="line-clamp-2 font-medium wrap-anywhere">{{ n.title }}</span>
                                    <span class="mt-0.5 block truncate text-xs text-muted-foreground">{{ n.game.name }}, {{ timeAgo(n.createdAt) }}</span>
                                </span>
                                <span v-if="!n.read" class="mt-1.5 size-2 shrink-0 rounded-full bg-primary"><span class="sr-only">New</span></span>
                            </component>
                        </li>
                    </ul>
                    <div v-if="hasMore" class="p-4"><Button variant="outline" class="w-full" :disabled="pending" @click="more()">Show more</Button></div>
                </template>
            </div>
        </SheetContent>
    </Sheet>
</template>
