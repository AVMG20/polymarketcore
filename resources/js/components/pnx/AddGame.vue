<script setup lang="ts">
import { Bot, Check, Copy, Wrench } from 'lucide-vue-next'
import { agentPrompt } from '#shared/agent-prompt'
import { Button } from '@/components/ui/button'
import type { CreateOwnAppPayload } from '@/composables/useMyApps'

/**
 * Two ways to add a game: a ready-made prompt for a coding agent (it makes a
 * developer token and puts it in the prompt), or registering the app by hand.
 */
defineProps<{ busy: boolean }>()
defineEmits<{ register: [payload: CreateOwnAppPayload] }>()

const way = ref<'agent' | 'hand'>('agent')
const ways = [
    { value: 'agent' as const, label: 'With an agent', icon: Bot },
    { value: 'hand' as const, label: 'By hand', icon: Wrench }
]

const { tokens, max, busy: tokenBusy, create } = useDeveloperTokens()
const { copied, copyText } = useCopy()
const origin = window.location.origin
const secret = ref<string | null>(null)
const prompt = computed(() => agentPrompt(origin, secret.value ?? 'pnxd_…'))
const full = computed(() => tokens.value.length >= max.value)

async function makePrompt() {
    const day = new Date().toLocaleDateString('en', { day: 'numeric', month: 'short' })
    const made = await create(`Agent, ${day}`)
    if (!made) return
    secret.value = made.secret
    await copyText(prompt.value)
}
</script>

<template>
    <div class="space-y-4">
        <PnxSegmented v-model="way" :options="ways" label="How to add a game" />

        <div v-if="way === 'agent'" class="space-y-3">
            <p class="text-sm text-muted-foreground">
                Paste this into Claude Code, Codex or another coding agent, in your game's project.
            </p>
            <pre class="max-h-72 overflow-auto whitespace-pre-wrap rounded-xl border bg-muted/50 p-4 font-mono text-xs leading-relaxed" tabindex="0">{{ prompt }}</pre>
            <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
                <Button v-if="!secret" variant="chunky" :disabled="tokenBusy || full" @click="makePrompt"><Copy /> Copy with a new token</Button>
                <Button v-else variant="chunky" @click="copyText(prompt)"><Check v-if="copied" /><Copy v-else /> {{ copied ? 'Copied' : 'Copy again' }}</Button>
                <p class="min-w-0 flex-1 text-xs text-muted-foreground">
                    <template v-if="full">You have {{ max }} tokens, the most you can have. Revoke one first.</template>
                    <template v-else-if="secret">The token is only shown now. Your game appears here once the agent has registered it.</template>
                    <template v-else>The token lets the agent add and change games for you. You can revoke it any time.</template>
                </p>
            </div>
        </div>
        <PnxRegisterAppForm v-else :busy="busy" @submit="$emit('register', $event)" />
    </div>
</template>
