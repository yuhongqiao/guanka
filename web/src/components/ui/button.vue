<script setup lang="ts">
withDefaults(
  defineProps<{
    type?: 'button' | 'submit'
    variant?: 'primary' | 'ghost'
    pending?: boolean
    disabled?: boolean
  }>(),
  { type: 'button', variant: 'primary', pending: false, disabled: false },
)
</script>

<template>
  <button
    :type="type"
    class="btn relative inline-flex h-8 items-center justify-center rounded-md px-3 text-sm font-medium disabled:opacity-50"
    :class="
      variant === 'ghost'
        ? 'border border-line bg-white text-ink hover:bg-canvas'
        : 'bg-primary text-white hover:bg-primary-hover'
    "
    :disabled="disabled || pending"
    :aria-busy="pending ? 'true' : undefined"
  >
    <span><slot /></span>
    <span
      v-if="pending"
      class="pointer-events-none absolute inset-y-0 left-1.5 flex items-center"
      data-testid="button-pending"
      aria-hidden="true"
    >
      <span class="spinner" />
    </span>
  </button>
</template>
