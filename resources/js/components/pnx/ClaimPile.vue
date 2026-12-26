<script setup lang="ts">
import { Button } from '@/components/ui/button'

/**
 * The daily claim: a pile of up to 10 days filling toward the cap. Claiming
 * sends the gems flying into the wallet chip in the header.
 */
const { claim, pending, canClaim, claimableGems, pile } = useClaim()
const { fly } = useGemFlight()
const button = ref<{ $el: Element } | null>(null)

const days = computed(() => pile.value?.days ?? 0)
const full = computed(() => !!pile.value && pile.value.gems >= pile.value.cap)

async function onClaim() {
    const from = button.value?.$el
    const amount = claimableGems.value
    const res = await claim()
    if (res) fly(from, Math.round(amount / 5))
}
</script>

<template>
    <div v-if="pile" class="flex items-center gap-4">
        <div class="min-w-0 flex-1 space-y-2">
            <p class="flex flex-wrap items-baseline justify-between gap-x-3">
                <span class="font-display font-bold">Daily gems</span>
                <span class="text-xs text-muted-foreground">
                    <span class="tabular">{{ pile.gems }}/{{ pile.cap }}</span>
                    <template v-if="full"> · full</template>
                    <template v-else-if="pile.gems === 0"> · next tomorrow</template>
                    <template v-else> · full in {{ pile.fullInDays }} {{ pile.fullInDays === 1 ? 'day' : 'days' }}</template>
                </span>
            </p>
            <div class="grid grid-cols-10 gap-1" role="img" :aria-label="`${pile.gems} of ${pile.cap} gems ready`">
                <span
                    v-for="i in 10"
                    :key="i"
                    class="h-2 rounded-full transition-colors duration-500"
                    :class="i <= days ? 'bg-gem' : 'bg-muted'"
                />
            </div>
        </div>
        <Button ref="button" variant="gem" :disabled="!canClaim" @click="onClaim">
            <PnxGemGlyph class="size-4" />
            <template v-if="claimableGems > 0">Claim {{ formatNumber(claimableGems) }}</template>
            <template v-else>Claimed</template>
        </Button>
        <span v-if="pending" class="sr-only" role="status">Claiming</span>
    </div>
</template>
