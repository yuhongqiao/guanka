<script setup lang="ts">
import { toRef } from 'vue'
import { useOverlayFocus, useReducedMotion } from '@/lib/motion'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: []; confirm: [] }>()
const reduced = useReducedMotion()
useOverlayFocus(toRef(props, 'open'))
</script>

<template>
  <Transition :name="reduced ? 'fade' : 'mask'">
    <div
      v-if="open"
      class="overlay-mask z-20 grid place-items-center p-4"
      @click.self="emit('close')"
    >
      <div
        class="dialog-panel static w-full max-w-md translate-none"
        :class="reduced ? 'motion-fade' : 'motion-pop'"
        data-overlay
        :data-motion="reduced ? 'fade' : 'pop'"
        role="alertdialog"
        :aria-label="title"
        @keydown.esc="emit('close')"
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
  </Transition>
</template>
