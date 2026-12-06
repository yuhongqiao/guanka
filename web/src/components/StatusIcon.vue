<script setup lang="ts">
import {
  Circle,
  CircleAlert,
  CircleCheck,
  CircleDashed,
  CircleDot,
  CircleMinus,
  Clock,
} from '@lucide/vue'
import { computed, type Component } from 'vue'

const props = withDefaults(defineProps<{ status: string; size?: number }>(), { size: 16 })

const icons: Record<string, Component> = {
  not_started: Circle,
  in_progress: CircleDot,
  pending_review: Clock,
  passed: CircleCheck,
  blocked: CircleAlert,
  skipped: CircleMinus,
  cancelled: CircleMinus,
  active: CircleDot,
  resolved: CircleCheck,
  closed: CircleMinus,
  completed: CircleCheck,
  obsolete: CircleMinus,
  waiting: Clock,
  received: Circle,
  developing: CircleDot,
  integrating: CircleDot,
  done: CircleCheck,
  wont: CircleMinus,
}

const icon = computed(() => icons[props.status] ?? CircleDashed)
</script>

<template>
  <component :is="icon" :size="size" :stroke-width="1.5" aria-hidden="true" />
</template>
