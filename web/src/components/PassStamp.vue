<script setup lang="ts">
import { useReducedMotion } from '@/lib/motion'

withDefaults(defineProps<{ play?: boolean; size?: number }>(), { play: false, size: 16 })
const reduced = useReducedMotion()
</script>

<template>
  <span
    class="pass-stamp"
    data-stamp="pass"
    :data-motion="reduced ? 'fade' : play ? 'pop' : 'still'"
    :style="{ width: `${size}px`, height: `${size}px` }"
    aria-hidden="true"
  >
    <svg class="pass-seal" viewBox="0 0 24 24">
      <circle cx="12" cy="12" r="8.5" />
      <path d="M8 12.2 10.6 14.8 16.2 9.2" />
    </svg>
    <span v-if="play && !reduced" class="pass-ripple" data-testid="pass-ripple" />
  </span>
</template>
