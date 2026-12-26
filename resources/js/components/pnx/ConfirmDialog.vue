<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'

/** Ask before something that is hard to undo. The default slot holds extra choices. */
withDefaults(defineProps<{ title: string, text?: string, action: string, variant?: 'destructive' | 'chunky' | 'gem', busy?: boolean }>(), { text: '', variant: 'destructive' })
defineEmits<{ confirm: [] }>()
const open = defineModel<boolean>('open', { required: true })
</script>

<template>
    <Dialog v-model:open="open">
        <DialogContent>
            <DialogHeader>
                <DialogTitle>{{ title }}</DialogTitle>
                <DialogDescription>{{ text }}</DialogDescription>
            </DialogHeader>
            <slot />
            <DialogFooter class="gap-2">
                <Button variant="outline" @click="open = false">Cancel</Button>
                <Button :variant="variant" :disabled="busy" @click="$emit('confirm')">{{ action }}</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
