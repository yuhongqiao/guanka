<script setup lang="ts">
import { X } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogRoot, DialogTitle } from 'reka-ui'
import { toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusOpenOverlay, useOverlayFocus, useReducedMotion } from '@/lib/motion'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()
const reduced = useReducedMotion()
const { t } = useI18n()
useOverlayFocus(toRef(props, 'open'))

function onOpen(value: boolean) {
  if (!value) emit('close')
}

function onOpenAutoFocus(event: Event) {
  event.preventDefault()
  const panel = event.target instanceof Element ? event.target : null
  focusOpenOverlay(panel)
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onOpen">
    <Transition :name="reduced ? 'fade' : 'mask'">
      <DialogOverlay v-if="open" class="overlay-mask" data-layer="sheet" />
    </Transition>
    <Transition :name="reduced ? 'fade' : 'sheet'">
      <DialogContent
        v-if="open"
        class="sheet-panel"
        :class="reduced ? 'motion-fade' : 'motion-drawer'"
        data-overlay
        data-layer="sheet"
        :data-motion="reduced ? 'fade' : 'drawer'"
        role="dialog"
        aria-modal="true"
        :aria-label="title"
        @open-auto-focus="onOpenAutoFocus"
        @keydown.esc="emit('close')"
      >
        <div class="overlay-head">
          <DialogTitle class="text-lg font-semibold">{{ title }}</DialogTitle>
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
