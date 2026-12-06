<script setup lang="ts">
const { me } = useMe()
</script>

<template>
    <HomeDashboard v-if="me" />
    <HomeLanding v-else />
</template>
