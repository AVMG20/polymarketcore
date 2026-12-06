<script setup lang="ts">
import { Package, Users } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

/** Admin section switch, shown at the top of each admin page. */
const path = usePath()
const tabs = [
    { to: '/admin/apps', label: 'Apps', icon: Package },
    { to: '/admin/players', label: 'Players', icon: Users }
]
</script>

<template>
    <nav class="flex gap-1.5" aria-label="Admin">
        <Button v-for="t in tabs" :key="t.to" :variant="path === t.to ? 'secondary' : 'ghost'" size="sm" as-child>
            <Link :href="t.to" :aria-current="path === t.to ? 'page' : undefined"><component :is="t.icon" /> {{ t.label }}</Link>
        </Button>
    </nav>
</template>
