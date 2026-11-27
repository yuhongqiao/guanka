<script setup lang="ts">
defineProps<{ name: string; kind?: string; owner?: string }>()
</script>

<template>
  <span v-if="kind === 'agent' && owner">AI（{{ name }}·{{ owner }}）</span>
  <span v-else-if="kind === 'agent'">AI（{{ name }}）</span>
  <span v-else>{{ name }}</span>
</template>
