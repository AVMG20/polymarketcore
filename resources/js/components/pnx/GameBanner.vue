<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'
import { Play } from 'lucide-vue-next'
import { parseGameVideo, youtubeEmbedUrl } from '#shared/game-video'

/**
 * The banner of a game card: the cover, else the thumbnail of its YouTube trailer, else the accent alone.
 * `active` (the card is hovered) shows a play badge and plays the trailer, unless motion is reduced or the screen is touch.
 */
const props = defineProps<{ cover: string | null, video: string | null, accent: string, active?: boolean }>()
const media = computed(() => parseGameVideo(props.video))
const src = computed(() => props.cover || (media.value?.kind === 'youtube' ? `https://i.ytimg.com/vi/${media.value.id}/hqdefault.jpg` : null))
const broken = ref(false)
const img = ref<HTMLImageElement | null>(null)
watch(src, () => { broken.value = false })
// An image that failed before hydration never fires @error: check it once mounted.
onMounted(() => { if (img.value?.complete && img.value.naturalWidth === 0) broken.value = true })

const canPreview = useMediaQuery('(hover: hover) and (prefers-reduced-motion: no-preference)')
const playing = computed(() => (props.active && canPreview.value ? media.value : null))
const ready = ref(false)
watch(playing, () => { ready.value = false })
</script>

<template>
    <div
        class="relative overflow-hidden"
        :style="{ background: `radial-gradient(80% 90% at 80% 15%, color-mix(in oklab, ${accent} 50%, transparent), transparent 70%), linear-gradient(135deg, color-mix(in oklab, ${accent} 40%, var(--card)), color-mix(in oklab, ${accent} 12%, var(--card)))` }"
    >
        <img
            v-if="src && !broken"
            ref="img"
            :src="src"
            alt=""
            class="absolute inset-0 size-full object-cover transition-transform duration-500 motion-safe:group-hover:scale-105"
            loading="lazy"
            @error="broken = true"
        >
        <!-- Three times the size, scaled back: YouTube picks the quality by player size, and its title and logo shrink with it. -->
        <!-- It ends just inside the banner, or a scaled card shows a line of it below the fade. -->
        <div v-if="playing" class="pointer-events-none absolute inset-x-0 bottom-0.5 top-0 overflow-hidden">
            <iframe
                v-if="playing.kind === 'youtube'"
                :src="youtubeEmbedUrl(playing, { autoplay: true, preview: true })"
                title="Trailer"
                allow="autoplay"
                referrerpolicy="strict-origin-when-cross-origin"
                tabindex="-1"
                aria-hidden="true"
                class="absolute left-1/2 top-1/2 aspect-video w-[300%] max-w-none -translate-x-1/2 -translate-y-1/2 scale-[0.36] transition-opacity delay-700 duration-300"
                :class="ready ? 'opacity-100' : 'opacity-0'"
                @load="ready = true"
            />
            <video
                v-else
                :src="playing.src"
                autoplay
                muted
                loop
                playsinline
                aria-hidden="true"
                class="absolute inset-0 size-full object-cover transition-opacity duration-300"
                :class="ready ? 'opacity-100' : 'opacity-0'"
                @playing="ready = true"
            />
        </div>
        <div class="pointer-events-none absolute inset-x-0 bottom-0 h-1/3 bg-gradient-to-t from-card to-transparent" aria-hidden="true" />
        <!-- Covers the pause button YouTube shows for its first seconds, then makes room for the trailer. -->
        <span
            class="pointer-events-none absolute left-1/2 top-1/2 flex size-12 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full bg-background text-foreground shadow-lg transition-opacity duration-300"
            :class="[active ? 'opacity-100' : 'opacity-0', ready ? 'opacity-0! delay-[4500ms]' : '']"
            aria-hidden="true"
        ><Play class="size-5 translate-x-px fill-current" /></span>
        <slot />
    </div>
</template>
