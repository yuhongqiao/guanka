<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'

const props = defineProps<{ code: string }>()
const { t } = useI18n()
const route = useRoute()

const { data: projects } = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})

const current = computed(() => projects.value?.items.find((item) => item.code === props.code))
</script>

<template>
  <div
    v-if="current || $slots.default"
    class="mb-5 flex flex-wrap items-center justify-between gap-3"
  >
    <span v-if="current" class="role-chip">{{ t(`role.${current.myRole ?? 'guest'}`) }}</span>
    <div v-if="$slots.default" class="min-w-0 flex-1">
      <slot />
    </div>
  </div>
  <p v-if="route.query.version" class="sr-only">{{ route.query.version }}</p>
</template>
