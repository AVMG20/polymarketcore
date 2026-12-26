<script setup lang="ts">
import { ArrowRight } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

const { data, pending } = useShowcaseGames()
const games = computed(() => data.value?.games ?? [])
</script>

<template>
    <div class="space-y-12 sm:space-y-14">
        <section class="flex flex-col gap-6 pt-4 sm:pt-8 lg:flex-row lg:items-end lg:justify-between">
            <div>
                <h1 class="text-4xl font-extrabold leading-[1.04] sm:text-6xl">
                    All your games. <span class="whitespace-nowrap text-primary">One place.</span>
                </h1>
                <p class="mt-3 text-base text-muted-foreground sm:text-lg">Free, in your browser, nothing to install.</p>
            </div>
            <div class="flex shrink-0 gap-3">
                <Button variant="chunky" size="lg" as-child>
                    <Link href="/register">Play free <ArrowRight /></Link>
                </Button>
                <Button variant="outline" size="lg" as-child>
                    <Link href="/login">Sign in</Link>
                </Button>
            </div>
        </section>

        <section v-if="pending || games.length" class="space-y-4">
            <h2 class="text-xl">Popular now</h2>
            <div v-if="pending && !games.length" class="grid grid-cols-2 gap-x-3 gap-y-6 sm:gap-x-5 sm:gap-y-9 lg:grid-cols-3" aria-hidden="true">
                <Skeleton v-for="i in 6" :key="i" class="aspect-video rounded-2xl" />
            </div>
            <ul v-else class="grid grid-cols-2 gap-x-3 gap-y-6 sm:gap-x-5 sm:gap-y-9 lg:grid-cols-3">
                <li v-for="(game, i) in games" :key="game.slug" :class="i === 0 && games.length > 2 ? 'col-span-2 lg:row-span-2' : ''">
                    <HomeShowcaseCard :game="game" :large="i === 0 && games.length > 2" />
                </li>
            </ul>
        </section>

        <section class="flex flex-col justify-between gap-4 rounded-2xl border bg-card px-5 py-5 sm:flex-row sm:items-center sm:px-6">
            <div>
                <h2 class="text-lg">Made a game?</h2>
                <p class="text-sm text-muted-foreground">Any web game can join. Your coding agent does the connecting.</p>
            </div>
            <Button variant="outline" class="self-start sm:self-center" as-child><Link href="/developers">Add your game</Link></Button>
        </section>
    </div>
</template>
