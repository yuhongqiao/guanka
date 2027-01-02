<script setup lang="ts">
import { X } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'
import { toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusOpenOverlay, useOverlayFocus, useReducedMotion } from '@/lib/motion'
import { onOverlayMaskPointerDown, useOverlayLayer } from '@/lib/overlay-stack'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: []; closed: [] }>()
const reduced = useReducedMotion()
const { t } = useI18n()
const open = toRef(props, 'open')
const { mark, zIndex, guardOutside, isTop } = useOverlayLayer(open)
useOverlayFocus(open)

function onOpen(value: boolean) {
  if (!value) emit('close')
}

function onMask(event: PointerEvent) {
  onOverlayMaskPointerDown(event, () => emit('close'))
}

function onEscape(event: KeyboardEvent) {
  if (!isTop()) return
  event.stopPropagation()
  emit('close')
}

function onOpenAutoFocus(event: Event) {
  event.preventDefault()
  const panel = event.target instanceof Element ? event.target : null
  focusOpenOverlay(panel)
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onOpen">
    <Transition appear :name="reduced ? 'fade' : 'mask'">
      <DialogOverlay
        v-if="open"
        class="overlay-mask"
        :data-overlay-order="mark"
        :style="{ zIndex }"
        @pointerdown="onMask"
      />
    </Transition>
    <Transition appear :name="reduced ? 'fade' : 'dialog'" @after-leave="emit('closed')">
      <DialogContent
        v-if="open"
        class="dialog-panel"
        :class="reduced ? 'motion-fade' : 'motion-pop'"
        data-overlay
        :data-overlay-order="mark"
        :data-motion="reduced ? 'fade' : 'pop'"
        :style="{ zIndex }"
        role="dialog"
        aria-modal="true"
        :aria-label="title"
        @open-auto-focus="onOpenAutoFocus"
        @pointer-down-outside="guardOutside"
        @keydown.esc="onEscape"
      >
        <div class="overlay-head">
          <DialogTitle class="text-lg font-semibold tracking-tight">{{ title }}</DialogTitle>
          <button
            type="button"
            class="icon-close"
            :aria-label="t('actions.close')"
            @click="emit('close')"
          >
            <X :size="18" :stroke-width="1.5" aria-hidden="true" />
          </button>
        </div>
        <div class="overlay-body">
          <slot />
        </div>
        <div v-if="$slots.footer" class="overlay-foot">
          <slot name="footer" />
        </div>
      </DialogContent>
    </Transition>
  </DialogRoot>
</template>
