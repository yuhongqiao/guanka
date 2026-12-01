<script setup lang="ts">
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'
import { toRef } from 'vue'
import { useOverlayFocus, useReducedMotion } from '@/lib/motion'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()
const reduced = useReducedMotion()
useOverlayFocus(toRef(props, 'open'))

function onOpen(value: boolean) {
  if (!value) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onOpen">
    <Transition :name="reduced ? 'fade' : 'mask'">
      <DialogOverlay v-if="open" class="overlay-mask" />
    </Transition>
    <Transition :name="reduced ? 'fade' : 'sheet'">
      <DialogContent
        v-if="open"
        class="sheet-panel"
        :class="reduced ? 'motion-fade' : 'motion-drawer'"
        data-overlay
        :data-motion="reduced ? 'fade' : 'drawer'"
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
    </Transition>
  </DialogRoot>
</template>
