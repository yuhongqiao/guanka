<script setup lang="ts">
import { useId } from 'vue'

withDefaults(
  defineProps<{
    type?: 'button' | 'submit'
    variant?: 'primary' | 'ghost' | 'danger'
    pending?: boolean
    disabled?: boolean
  }>(),
  { type: 'button', variant: 'primary', pending: false, disabled: false },
)

const labelId = useId()

// A footer button sits outside its form and points at it with the form attribute.
// jsdom does not run that activation for Vue Test Utils' click event, so submit here.
// preventDefault keeps a real browser from submitting a second time.
function submitOwner(event: MouseEvent) {
  const button = event.currentTarget
  if (!(button instanceof HTMLButtonElement) || button.type !== 'submit') return
  const form = button.form
  if (!form) return
  event.preventDefault()
  form.requestSubmit(button)
}
</script>

<template>
  <button
    :type="type"
    class="btn relative inline-flex h-8 items-center justify-center rounded-md px-3 text-sm font-medium disabled:opacity-50"
    :class="
      variant === 'ghost'
        ? 'border border-line bg-white text-ink hover:bg-canvas'
        : variant === 'danger'
          ? 'bg-danger text-white'
          : 'bg-primary text-white hover:bg-primary-hover'
    "
    :disabled="disabled || pending"
    :aria-busy="pending ? 'true' : undefined"
    :aria-labelledby="labelId"
    @click="submitOwner"
  >
    <span :id="labelId" class="btn-label"><slot /></span>
    <span v-if="pending" class="btn-spinner" data-testid="button-pending" aria-hidden="true">
      <span class="spinner" />
    </span>
  </button>
</template>
