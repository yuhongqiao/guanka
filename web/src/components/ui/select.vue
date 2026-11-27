<script setup lang="ts">
const model = defineModel<string>({ default: '' })
</script>

<template>
  <select
    v-model="model"
    class="w-full rounded-lg border border-neutral-300 bg-white px-3 py-2 text-sm outline-none focus:border-orange-800 focus:ring-2 focus:ring-orange-800/15"
  >
    <slot />
  </select>
</template>
