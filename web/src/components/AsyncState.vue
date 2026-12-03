<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { ApiError } from '@/api/client'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Skeleton from '@/components/ui/skeleton.vue'
import { plainError } from '@/lib/errors'
import { SKELETON_DELAY } from '@/lib/motion'

const props = defineProps<{
  pending: boolean
  error: unknown
  empty?: boolean
  missingTo?: string
  missingLabel?: string
}>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const visible = ref(false)
let timer = 0
const missing = computed(() => {
  if (!props.missingTo || !props.missingLabel) return false
  const err = props.error
  return err instanceof ApiError && (err.status === 404 || err.code === 'NOT_FOUND')
})

watch(
  () => props.pending,
  (pending) => {
    window.clearTimeout(timer)
    if (!pending) {
      visible.value = false
      return
    }
    visible.value = false
    timer = window.setTimeout(() => {
      visible.value = true
    }, SKELETON_DELAY)
  },
  { immediate: true },
)

onUnmounted(() => window.clearTimeout(timer))

function message() {
  return props.error ? plainError((key, values) => t(key, values ?? {}), props.error) : ''
}
</script>

<template>
  <div v-if="pending && visible" class="space-y-2" aria-busy="true">
    <Skeleton />
    <Skeleton />
    <p class="text-sm text-muted">{{ t('states.loading') }}</p>
  </div>
  <div v-else-if="pending" aria-busy="true" />
  <EmptyState v-else-if="missing">
    <p class="text-base font-medium">{{ t('states.missing') }}</p>
    <RouterLink v-if="missingTo" class="go-person" :to="missingTo">{{ missingLabel }}</RouterLink>
  </EmptyState>
  <div v-else-if="error" class="space-y-2">
    <Alert>{{ message() }}</Alert>
    <Button variant="ghost" @click="emit('retry')">{{ t('actions.retry') }}</Button>
  </div>
  <EmptyState v-else-if="empty">
    <slot name="empty">
      <p>{{ t('states.empty') }}</p>
    </slot>
  </EmptyState>
  <slot v-else />
</template>
