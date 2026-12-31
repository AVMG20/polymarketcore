<script setup lang="ts">
import { Check, Copy } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

/** The command that connects Claude Code to the hub's MCP server, with a developer token made on the spot. */
const { tokens, max, busy, create } = useDeveloperTokens()
const { copied, copyText } = useCopy()
const secret = ref<string | null>(null)
const command = computed(() => `claude mcp add --transport http --scope user polynux ${window.location.origin}/mcp --header "Authorization: Bearer ${secret.value ?? 'pnxd_…'}"`)
const full = computed(() => tokens.value.length >= max.value)

async function copyCommand() {
    if (!secret.value) {
        const made = await create('Claude')
        if (!made) return
        secret.value = made.secret
    }
    await copyText(command.value)
}
</script>

<template>
    <div class="space-y-3">
        <pre class="overflow-auto whitespace-pre-wrap wrap-anywhere rounded-xl border bg-muted/50 p-4 font-mono text-xs leading-relaxed" tabindex="0">{{ command }}</pre>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <Button variant="outline" :disabled="busy || (full && !secret)" @click="copyCommand">
                <Check v-if="copied" /><Copy v-else /> {{ copied ? 'Copied' : secret ? 'Copy again' : 'Copy with a new token' }}
            </Button>
            <p class="min-w-0 flex-1 basis-60 text-xs text-muted-foreground">
                <template v-if="full && !secret">You have {{ max }} tokens, the most you can have. Revoke one first.</template>
                <template v-else-if="secret">Run it in a terminal. The token is only shown now.</template>
                <template v-else>Other agents that speak MCP work too: same address, same header.</template>
            </p>
        </div>
    </div>
</template>
