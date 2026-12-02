<script setup lang="ts">
import {
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogOverlay,
  AlertDialogPortal,
  AlertDialogRoot,
  AlertDialogTitle,
} from 'reka-ui'
import { toRef } from 'vue'
import { focusOpenOverlay, useOverlayFocus, useReducedMotion } from '@/lib/motion'
import { onOverlayMaskPointerDown, useOverlayLayer } from '@/lib/overlay-stack'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()
const reduced = useReducedMotion()
const open = toRef(props, 'open')
const { mark, zIndex, guardOutside } = useOverlayLayer(open)
useOverlayFocus(open)

function onOpen(value: boolean) {
  if (!value) emit('close')
}

function onMask(event: PointerEvent) {
  onOverlayMaskPointerDown(event, () => emit('close'))
}

function onOpenAutoFocus(event: Event) {
  event.preventDefault()
  const panel = event.target instanceof Element ? event.target : null
  focusOpenOverlay(panel)
}
</script>

<template>
  <AlertDialogRoot :open="open" @update:open="onOpen">
    <AlertDialogPortal to="body">
      <AlertDialogOverlay
        v-if="open"
        class="overlay-mask"
        data-layer="confirm"
        :data-overlay-order="mark"
        :style="{ zIndex }"
        @pointerdown="onMask"
      />
      <AlertDialogContent
        v-if="open"
        class="dialog-panel confirm-panel"
        :class="reduced ? 'motion-fade' : 'motion-pop'"
        data-overlay
        data-layer="confirm"
        :data-overlay-order="mark"
        :data-motion="reduced ? 'fade' : 'pop'"
        :style="{ zIndex }"
        :aria-label="title"
        @open-auto-focus="onOpenAutoFocus"
        @pointer-down-outside="guardOutside"
      >
        <div class="overlay-head">
          <AlertDialogTitle class="text-lg font-semibold">{{ title }}</AlertDialogTitle>
        </div>
        <AlertDialogDescription class="overlay-body text-sm">
          <slot />
        </AlertDialogDescription>
        <div class="overlay-foot">
          <slot name="actions" />
        </div>
      </AlertDialogContent>
    </AlertDialogPortal>
  </AlertDialogRoot>
</template>
