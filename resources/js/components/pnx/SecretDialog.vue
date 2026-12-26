<script setup lang="ts">
import { Check, Copy } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'

/** A key or token that is shown once: open while `secret` is set. */
const props = defineProps<{ secret: string | null | undefined, title: string }>()
const emit = defineEmits<{ close: [] }>()
const { copied, copyText } = useCopy()
const open = computed({
    get: () => !!props.secret,
    set: (value: boolean) => {
        if (!value) emit('close')
    }
})
</script>

<template>
    <Dialog v-model:open="open">
        <DialogContent>
            <DialogHeader>
                <DialogTitle>{{ title }}</DialogTitle>
                <DialogDescription><slot>You only see it now, so copy it before you close this.</slot></DialogDescription>
            </DialogHeader>
            <code class="block break-all rounded-xl bg-muted p-3 font-mono text-sm">{{ secret }}</code>
            <Button variant="chunky" @click="secret && copyText(secret)">
                <Check v-if="copied" /><Copy v-else /> {{ copied ? 'Copied' : 'Copy' }}
            </Button>
        </DialogContent>
    </Dialog>
</template>
