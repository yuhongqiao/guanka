<script setup lang="ts">
defineProps<{ name: string; kind?: string; owner?: string }>()
</script>

<template>
  <span v-if="kind === 'agent' && owner">AI（{{ name }}·{{ owner }}）</span>
  <span v-else-if="kind === 'agent'">AI（{{ name }}）</span>
  <span v-else-if="kind === 'external'" :title="name + ' · ' + $t('states.historicalPersonHint')">
    <span class="mr-1 rounded bg-neutral-100 px-1 text-xs text-muted">{{
      $t('states.historicalPerson')
    }}</span><span class="max-w-full truncate">{{ name }}</span>
  </span>
  <span v-else>{{ name }}</span>
</template>
