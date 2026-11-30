<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ status: string; label?: string }>()
const { t, te } = useI18n()
const text = computed(() => {
  const key = `status.${props.status}`
  return te(key) ? String(t(key)) : props.status
})
const title = computed(() => (props.label ? `${props.label} ${text.value}` : text.value))
</script>

<template>
  <span class="phase-cell" :data-status="status" :title="title">
    <span class="sr-only">{{ title }}</span>
  </span>
</template>
