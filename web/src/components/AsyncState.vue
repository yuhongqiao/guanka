<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Skeleton from '@/components/ui/skeleton.vue'
import { errorText } from '@/lib/errors'

const props = defineProps<{ pending: boolean; error: unknown; empty?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const message = computed(() =>
  props.error ? errorText((key, values) => t(key, values ?? {}), props.error) : '',
)
</script>

<template>
  <div v-if="pending" class="space-y-2" aria-busy="true">
    <Skeleton />
    <p class="text-sm text-neutral-500">{{ t('states.loading') }}</p>
  </div>
  <div v-else-if="error" class="space-y-2">
    <Alert>{{ message }}</Alert>
    <Button variant="ghost" @click="emit('retry')">{{ t('actions.retry') }}</Button>
  </div>
  <p v-else-if="empty" class="text-sm text-neutral-500">{{ t('states.empty') }}</p>
  <slot v-else />
</template>
