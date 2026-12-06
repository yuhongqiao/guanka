<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PassStamp from '@/components/PassStamp.vue'
import StatusIcon from '@/components/StatusIcon.vue'

const props = defineProps<{
  status: string
  label?: string
  compact?: boolean
  stamp?: boolean
  play?: boolean
}>()
const { t, te } = useI18n()
const statusText = computed(() => {
  const key = `status.${props.status}`
  return te(key) ? String(t(key)) : props.status
})
</script>

<template>
  <span class="status" :class="{ 'status-compact': compact }" :data-status="status">
    <PassStamp v-if="stamp && status === 'passed'" :play="play" />
    <StatusIcon v-else :status="status" />
    <span v-if="label" :class="{ 'sr-only': compact }">{{ label }}</span>
    <span class="sr-only">{{ statusText }}</span>
  </span>
</template>
