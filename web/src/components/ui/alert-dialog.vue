<script setup lang="ts">
defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: []; confirm: [] }>()
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-20 flex items-center justify-center bg-black/30 p-4"
    @click.self="emit('close')"
  >
    <div
      class="w-full max-w-md rounded-lg bg-white p-4 shadow-lg"
      role="alertdialog"
      :aria-label="title"
    >
      <h2 class="text-lg font-semibold">{{ title }}</h2>
      <div class="mt-3 text-sm">
        <slot />
      </div>
      <div class="mt-4 flex justify-end gap-2">
        <slot name="actions" />
      </div>
    </div>
  </div>
</template>
