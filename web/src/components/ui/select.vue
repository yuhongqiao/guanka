<script setup lang="ts">
import { computed, useAttrs } from 'vue'

const model = defineModel<string>({ default: '' })
const attrs = useAttrs()
const invalid = computed(() => attrs['aria-invalid'] === true || attrs['aria-invalid'] === 'true')
</script>

<template>
  <select
    v-model="model"
    class="h-8 w-full rounded-md border bg-white px-3 text-sm text-ink outline-none"
    :class="invalid ? 'border-danger focus:border-danger' : 'border-line focus:border-primary'"
  >
    <slot />
  </select>
</template>
