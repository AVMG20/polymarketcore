<script setup lang="ts">
import { ConfigProvider } from 'reka-ui'
import { Toaster } from '@/components/ui/sonner'

// vue-sonner's stylesheet is imported in resources/css/app.css.
const colorMode = useColorMode()
const toastTheme = computed(() => (colorMode.value === 'light' ? 'light' : 'dark'))
</script>

<template>
    <!-- html sets scrollbar-gutter: stable, so dialogs must not add extra body padding on scroll lock. -->
    <ConfigProvider :scroll-body="false">
        <slot />
        <Toaster rich-colors position="top-center" :theme="toastTheme" />
    </ConfigProvider>
</template>
