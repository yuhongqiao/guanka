<script setup lang="ts">
defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-30 flex items-center justify-center bg-neutral-950/45 p-4 backdrop-blur-[2px]"
    @click.self="emit('close')"
  >
    <div
      class="w-full max-w-lg rounded-2xl bg-white p-6 shadow-2xl"
      role="dialog"
      :aria-label="title"
    >
      <h2 class="text-lg font-semibold tracking-tight">{{ title }}</h2>
      <div class="mt-4">
        <slot />
      </div>
    </div>
  </div>
</template>
