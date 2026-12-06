<script setup lang="ts">
import { Compass, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

const props = defineProps<{ error: { status: number, message: string } }>()
const notFound = computed(() => props.error.status === 404)
const home = () => router.visit('/')
const retry = () => window.location.reload()
</script>

<template>
    <div class="mx-auto flex max-w-sm flex-col items-center gap-3 pt-8 text-center sm:pt-16">
        <span class="flex size-16 items-center justify-center rounded-3xl" :class="notFound ? 'bg-primary/15 text-primary' : 'bg-destructive/10 text-destructive'">
            <component :is="notFound ? Compass : TriangleAlert" class="size-8" aria-hidden="true" />
        </span>
        <p class="tabular text-5xl font-bold">{{ notFound ? '404' : error.status || '500' }}</p>
        <h1 class="text-xl">{{ notFound ? 'Not found' : 'Something broke' }}</h1>
        <div class="mt-2 flex flex-wrap justify-center gap-2">
            <Button variant="chunky" @click="home">Home</Button>
            <Button v-if="!notFound" variant="outline" @click="retry">Retry</Button>
        </div>
    </div>
</template>
