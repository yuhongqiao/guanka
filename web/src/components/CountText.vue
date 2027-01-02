<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { prefersReducedMotion } from '@/lib/motion'

const props = defineProps<{ value: number }>()
const shown = ref(props.value)
let frame = 0

watch(
  () => props.value,
  (next, prev) => {
    cancelAnimationFrame(frame)
    if (prefersReducedMotion() || prev === undefined || prev === next) {
      shown.value = next
      return
    }
    const from = shown.value
    const start = performance.now()
    const tick = (now: number) => {
      const ratio = Math.max(0, Math.min(1, (now - start) / 300))
      shown.value = Math.round(from + (next - from) * ratio)
      if (ratio < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
  },
)

onUnmounted(() => cancelAnimationFrame(frame))
</script>

<template>
  <span class="tabular">{{ shown }}</span>
</template>
