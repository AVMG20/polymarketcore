<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'
import { youtubeEmbedUrl, type GameVideo } from '#shared/game-video'

/** The trailer on a game's page: plays muted on its own (not with reduced motion), with the player's controls for sound. */
defineProps<{ video: GameVideo, name: string, cover: string | null }>()
const autoplay = useMediaQuery('(prefers-reduced-motion: no-preference)')
</script>

<template>
    <div class="aspect-video bg-black">
        <iframe
            v-if="video.kind === 'youtube'"
            :src="youtubeEmbedUrl(video, { autoplay })"
            :title="`${name} trailer`"
            allow="autoplay; encrypted-media; fullscreen; picture-in-picture"
            referrerpolicy="strict-origin-when-cross-origin"
            allowfullscreen
            class="size-full"
        />
        <video v-else :src="video.src" :poster="cover ?? undefined" :autoplay="autoplay" muted loop playsinline controls :aria-label="`${name} trailer`" class="size-full" />
    </div>
</template>
