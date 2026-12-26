<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { CreateOwnAppPayload } from '@/composables/useMyApps'

/** Register an app by hand. The id follows the name until it is typed in. */
defineProps<{ busy: boolean }>()
const emit = defineEmits<{ submit: [payload: CreateOwnAppPayload] }>()

const name = ref('')
const typedId = ref<string | null>(null)
const baseUrl = ref('')
const repoUrl = ref('')
const id = computed({
    get: () => typedId.value ?? name.value.toLowerCase().normalize('NFD').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40),
    set: value => (typedId.value = value)
})

function submit() {
    emit('submit', { id: id.value.trim(), name: name.value.trim(), baseUrl: baseUrl.value.trim(), repoUrl: repoUrl.value.trim() || null })
}
</script>

<template>
    <form class="space-y-4" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-1.5">
                <Label for="new-app-name">Name</Label>
                <Input id="new-app-name" v-model="name" placeholder="My Game" maxlength="60" required />
            </div>
            <div class="space-y-1.5">
                <Label for="new-app-id">Id</Label>
                <Input id="new-app-id" v-model="id" placeholder="my-game" pattern="[a-z0-9\-]{2,40}" title="2 to 40 lowercase letters, digits and dashes" class="font-mono" required />
            </div>
        </div>
        <div class="space-y-1.5">
            <Label for="new-app-base">Where it runs</Label>
            <Input id="new-app-base" v-model="baseUrl" type="url" inputmode="url" placeholder="https://mygame.example.com" required />
        </div>
        <div class="space-y-1.5">
            <Label for="new-app-repo">Code <span class="font-normal text-muted-foreground">(optional)</span></Label>
            <Input id="new-app-repo" v-model="repoUrl" type="url" inputmode="url" placeholder="https://github.com/me/my-game" maxlength="500" />
        </div>
        <div class="flex items-center justify-between gap-4">
            <p class="text-xs text-muted-foreground">Next you get an API key. Your game's server uses it to list its games here.</p>
            <Button type="submit" variant="chunky" :disabled="busy">Register</Button>
        </div>
    </form>
</template>
