<script setup lang="ts">
const model = defineModel<string>({ default: '' })
</script>

<template>
  <textarea
    v-model="model"
    class="w-full rounded-md border border-line bg-white px-3 py-2 text-sm text-ink outline-none focus:border-primary"
  />
</template>
