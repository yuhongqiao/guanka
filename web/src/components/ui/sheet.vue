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
    <DialogOverlay v-if="open" class="fixed inset-0 z-30 bg-ink/30" />
    <DialogContent
      v-if="open"
      class="fixed inset-y-0 right-0 z-40 flex w-[560px] max-w-full flex-col border-l border-line bg-white p-6"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
      @keydown.esc="emit('close')"
    >
      <DialogTitle class="text-lg font-semibold">{{ title }}</DialogTitle>
      <div class="mt-4 min-h-0 flex-1 overflow-auto">
        <slot />
      </div>
    </DialogContent>
  </DialogRoot>
</template>
