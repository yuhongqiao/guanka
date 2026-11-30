<script setup lang="ts">
withDefaults(defineProps<{ type?: 'button' | 'submit'; variant?: 'primary' | 'ghost' }>(), {
  type: 'button',
  variant: 'primary',
})
</script>

<template>
  <button
    :type="type"
    class="inline-flex h-8 items-center justify-center rounded-md px-3 text-sm font-medium transition disabled:opacity-50"
    :class="
      variant === 'ghost'
        ? 'border border-line bg-white text-ink hover:bg-canvas'
        : 'bg-primary text-white hover:bg-primary-hover'
    "
  >
    <slot />
  </button>
</template>
