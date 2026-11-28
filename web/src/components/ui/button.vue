<script setup lang="ts">
withDefaults(defineProps<{ type?: 'button' | 'submit'; variant?: 'primary' | 'ghost' }>(), {
  type: 'button',
  variant: 'primary',
})
</script>

<template>
  <button
    :type="type"
    class="inline-flex items-center justify-center rounded-lg px-3.5 py-2 text-sm font-medium transition active:translate-y-px disabled:opacity-50"
    :class="
      variant === 'ghost'
        ? 'border border-neutral-300 bg-white text-neutral-800 hover:bg-neutral-100'
        : 'bg-orange-800 text-white shadow-sm hover:bg-orange-900'
    "
  >
    <slot />
  </button>
</template>
