<script setup lang="ts">
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'

defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()

function onOpen(value: boolean) {
  if (!value) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onOpen">
    <DialogOverlay v-if="open" class="fixed inset-0 z-30 bg-neutral-950/45" />
    <DialogContent
      v-if="open"
      class="fixed top-1/2 left-1/2 z-40 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-2xl bg-white p-6 shadow-2xl"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
      @keydown.esc="emit('close')"
    >
      <DialogTitle class="text-lg font-semibold tracking-tight">{{ title }}</DialogTitle>
      <div class="mt-4">
        <slot />
      </div>
    </DialogContent>
  </DialogRoot>
</template>
