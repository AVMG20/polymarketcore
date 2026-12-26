<script setup lang="ts">
import { Card, CardContent } from '@/components/ui/card'

const POPULAR = 6
const CONTINUE = 4

const { me } = useMe()
const { data: gamesData, pending: gamesPending, error: gamesError, refresh: refreshGames } = useGames()
const { data: feed, pending: feedPending } = useFeed()

const listed = computed(() => (gamesData.value?.games ?? []).filter(g => g.visibility === 'public' && g.app.verified))
const popular = computed(() => listed.value.slice(0, POPULAR))
const recent = computed(() => (gamesData.value?.games ?? [])
    .filter(g => g.playedAt)
    .sort((a, b) => Date.parse(b.playedAt!) - Date.parse(a.playedAt!))
    .slice(0, CONTINUE))
const feedPreview = computed(() => (feed.value?.events ?? []).slice(0, 6))
</script>

<template>
    <div v-if="me" class="space-y-10">
        <h1 class="sr-only">Home</h1>

        <section class="grid gap-x-8 gap-y-5 rounded-2xl border bg-card p-4 sm:p-5 md:grid-cols-[3fr_2fr]" aria-label="Your gems and stars">
            <PnxClaimPile />
            <div class="flex items-center gap-4 border-t pt-5 md:border-l md:border-t-0 md:pl-8 md:pt-0">
                <Link :href="`/players/${me.id}`" class="shrink-0 rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50" aria-label="Your profile">
                    <PnxPlayerAvatar :name="me.name" :image="me.image" :emblem="me.emblem" :prestige="me.prestige" class="size-11" />
                </Link>
                <div class="min-w-0 flex-1"><PnxTitleProgress :title="me.title" :stars="me.stars" :next="me.nextTitle" /></div>
            </div>
        </section>

        <section v-if="recent.length" class="space-y-4">
            <h2 class="text-xl">Jump back in</h2>
            <ul class="grid grid-cols-2 gap-3 lg:grid-cols-4">
                <li v-for="game in recent" :key="game.slug" class="min-w-0"><PnxContinueTile :game="game" /></li>
            </ul>
        </section>

        <section class="space-y-4">
            <div class="flex items-baseline justify-between gap-3">
                <h2 class="text-xl">Popular now</h2>
                <Link href="/games" class="text-sm font-medium text-primary hover:underline">All {{ listed.length || '' }} games</Link>
            </div>
            <PnxGamesGrid :games="popular" :pending="gamesPending && !gamesData" :error="!!gamesError && !gamesData" untitled-first @retry="refreshGames()" />
        </section>

        <section class="space-y-4">
            <div class="flex items-baseline justify-between gap-3">
                <h2 class="text-xl">Around Polynux</h2>
                <Link href="/feed" class="text-sm font-medium text-primary hover:underline">Feed</Link>
            </div>
            <Card class="py-2">
                <CardContent>
                    <PnxFeedSkeleton v-if="feedPending && !feedPreview.length" />
                    <ul v-else-if="feedPreview.length" class="divide-y">
                        <PnxFeedItem v-for="e in feedPreview" :key="e.id" :event="e" />
                    </ul>
                    <p v-else class="py-6 text-center text-sm text-muted-foreground">Nothing yet</p>
                </CardContent>
            </Card>
        </section>
    </div>
</template>
