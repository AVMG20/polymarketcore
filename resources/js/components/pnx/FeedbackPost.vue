<script setup lang="ts">
import { Trash2 } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import type { FeedbackPost } from '#shared/types/api'

/** One message in a feedback thread: who wrote it, when, the text, and delete for its author and admins. */
const props = defineProps<{ post: FeedbackPost }>()
defineEmits<{ remove: [] }>()
const body = computed(() => renderMarkdown(props.post.body))
</script>

<template>
    <article class="flex gap-3">
        <Link :href="`/players/${post.author.id}`" class="shrink-0 self-start max-sm:hidden" tabindex="-1" aria-hidden="true">
            <PnxPlayerAvatar :name="post.author.name" :image="post.author.image" :emblem="post.author.emblem" :prestige="post.author.prestige" class="size-9" />
        </Link>
        <div class="min-w-0 flex-1 rounded-2xl border bg-card" :class="post.maker ? 'border-primary/40' : ''">
            <header class="flex min-h-11 items-center gap-2 border-b px-4 py-1.5 text-sm">
                <Link :href="`/players/${post.author.id}`" class="min-w-0 truncate font-semibold hover:underline">{{ post.author.name }}</Link>
                <Badge v-if="post.maker" variant="secondary">Maker</Badge>
                <time :datetime="post.createdAt" :title="new Date(post.createdAt).toLocaleString('en')" class="shrink-0 text-xs text-muted-foreground">{{ timeAgo(post.createdAt) }}</time>
                <Button v-if="post.canDelete" size="icon-sm" variant="ghost" class="-mr-2 ml-auto text-muted-foreground hover:text-destructive" aria-label="Delete" title="Delete" @click="$emit('remove')"><Trash2 /></Button>
            </header>
            <div v-if="body" class="prose-lite px-4 py-2 text-sm leading-relaxed wrap-anywhere" v-html="body" />
            <p v-else class="px-4 py-3 text-sm text-muted-foreground">No details</p>
        </div>
    </article>
</template>
