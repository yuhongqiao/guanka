<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PassStamp from '@/components/PassStamp.vue'
import StatusIcon from '@/components/StatusIcon.vue'

const props = defineProps<{ status: string; label?: string; stamp?: boolean; play?: boolean }>()
const { t, te } = useI18n()
const text = computed(() => {
  const key = `status.${props.status}`
  return te(key) ? String(t(key)) : props.status
})
const title = computed(() => (props.label ? `${props.label} ${text.value}` : text.value))
</script>

<template>
  <span class="phase-cell" :data-status="status" :title="title">
    <PassStamp v-if="stamp && status === 'passed'" :play="play" />
    <StatusIcon v-else :status="status" />
    <span class="sr-only">{{ title }}</span>
  </span>
</template>
