<script setup lang="ts">
import { MessageSquare, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

const { data, threads, pending, error, refresh, hasMore, loadingMore, more } = useMyFeedback()
</script>

<template>
    <div class="mx-auto max-w-3xl space-y-6">
        <header class="space-y-1">
            <h1 class="text-3xl">My feedback</h1>
            <p class="text-sm text-muted-foreground">
                Bugs and ideas you sent in.
                <Link href="/settings/developer#agent" class="font-medium text-primary hover:underline">Send them from Claude too</Link>
            </p>
        </header>

        <div v-if="pending && !data" class="space-y-2" aria-hidden="true">
            <Skeleton v-for="i in 4" :key="i" class="h-16 rounded-2xl" />
        </div>
        <PnxStateBlock v-else-if="error && !data" :icon="TriangleAlert" tone="error" title="Couldn't load your feedback">
            <Button variant="outline" @click="refresh()">Try again</Button>
        </PnxStateBlock>
        <PnxStateBlock v-else-if="!threads.length" :icon="MessageSquare" title="Nothing sent in yet" text="Found a bug or have an idea? Open a game's page and tell the maker.">
            <Button variant="outline" as-child><Link href="/games">All games</Link></Button>
        </PnxStateBlock>
        <template v-else>
            <PnxFeedbackList :threads="threads" mine />
            <Button v-if="hasMore" variant="outline" class="w-full" :disabled="loadingMore" @click="more()">Show more</Button>
        </template>
    </div>
</template>
