<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { statusMark } from '@/lib/phases'

const props = defineProps<{ status: string; label?: string; compact?: boolean }>()
const { t, te } = useI18n()
const statusText = computed(() => {
  const key = `status.${props.status}`
  return te(key) ? String(t(key)) : props.status
})
</script>

<template>
  <span class="status" :class="{ 'status-compact': compact }" :data-status="status">
    <span aria-hidden="true">{{ statusMark(status) }}</span>
    <span v-if="label" :class="{ 'sr-only': compact }">{{ label }}</span>
    <span class="sr-only">{{ statusText }}</span>
  </span>
</template>
