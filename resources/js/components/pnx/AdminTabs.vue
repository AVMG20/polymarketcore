<script setup lang="ts">
import { Gamepad2, Users } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

/** Admin section switch, shown at the top of each admin page. */
const path = usePath()
const review = useAwaitingReview()
const tabs = [
    { to: '/admin/apps', label: 'Games', icon: Gamepad2 },
    { to: '/admin/players', label: 'Players', icon: Users }
]
</script>

<template>
    <nav class="flex gap-1.5" aria-label="Admin">
        <Button v-for="t in tabs" :key="t.to" :variant="path === t.to ? 'secondary' : 'ghost'" size="sm" as-child>
            <Link :href="t.to" :aria-current="path === t.to ? 'page' : undefined"><component :is="t.icon" /> {{ t.label }} <Badge v-if="t.to === '/admin/apps' && review" class="tabular">{{ review }}</Badge></Link>
        </Button>
    </nav>
</template>
