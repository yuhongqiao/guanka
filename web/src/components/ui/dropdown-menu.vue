<script setup lang="ts">
import { nextTick } from 'vue'
import { useReducedMotion } from '@/lib/motion'

const reduced = useReducedMotion()

function onToggle(event: Event) {
  const details = event.currentTarget
  if (!(details instanceof HTMLDetailsElement)) return
  if (!details.open) {
    details.querySelector('summary')?.focus()
    return
  }
  void nextTick(() => {
    details.querySelector<HTMLElement>('.pop-layer button, .pop-layer a, .pop-layer input')?.focus()
  })
}
</script>

<template>
  <details class="relative" @toggle="onToggle">
    <summary class="cursor-pointer list-none text-sm"><slot name="trigger" /></summary>
    <div
      class="pop-layer absolute right-0 z-10 mt-1 min-w-40 border border-line bg-white p-1"
      :data-motion="reduced ? 'fade' : 'pop'"
    >
      <slot />
    </div>
  </details>
</template>
