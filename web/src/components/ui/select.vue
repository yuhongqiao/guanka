<script setup lang="ts">
const model = defineModel<string>({ default: '' })
</script>

<template>
  <select
    v-model="model"
    class="h-8 w-full rounded-md border border-line bg-white px-3 text-sm text-ink outline-none focus:border-primary"
  >
    <slot />
  </select>
</template>
