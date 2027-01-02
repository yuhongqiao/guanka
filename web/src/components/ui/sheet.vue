<script setup lang="ts">
import { Maximize2, Minimize2, X } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'
import { ref, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusOpenOverlay, useOverlayFocus, useReducedMotion } from '@/lib/motion'
import { onOverlayMaskPointerDown, useOverlayLayer } from '@/lib/overlay-stack'

const props = defineProps<{ open: boolean; title: string; editor?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const enlarged = ref(false)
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
        data-layer="sheet"
        :data-overlay-order="mark"
        :style="{ zIndex }"
        @pointerdown="onMask"
      />
    </Transition>
    <Transition appear :name="reduced ? 'fade' : editor ? 'dialog' : 'sheet'">
      <DialogContent
        v-if="open"
        class="sheet-panel"
        :class="{
          'editor-panel': editor,
          'editor-expanded': enlarged,
          'motion-fade': reduced,
          'motion-drawer': !editor && !reduced,
        }"
        data-overlay
        data-layer="sheet"
        :data-overlay-order="mark"
        :data-motion="reduced ? 'fade' : editor ? 'dialog' : 'drawer'"
        :style="{ zIndex }"
        role="dialog"
        aria-modal="true"
        :aria-label="title"
        @open-auto-focus="onOpenAutoFocus"
        @pointer-down-outside="guardOutside"
        @keydown.esc="onEscape"
      >
        <div class="overlay-head">
          <div class="flex min-w-0 items-center gap-3">
            <slot name="icon" />
            <DialogTitle class="text-lg font-semibold" :class="{ 'shrink-0': editor }">{{
              title
            }}</DialogTitle>
            <slot name="context" />
          </div>
          <button
            v-if="editor"
            type="button"
            class="editor-resize icon-button"
            :aria-label="enlarged ? t('actions.restoreSize') : t('actions.enlarge')"
            :title="enlarged ? t('actions.restoreSize') : t('actions.enlarge')"
            :aria-pressed="enlarged"
            @click="enlarged = !enlarged"
          >
            <component :is="enlarged ? Minimize2 : Maximize2" :size="17" aria-hidden="true" />
          </button>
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
