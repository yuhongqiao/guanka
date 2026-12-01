<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import { showWhen } from '@/lib/date'

const { t } = useI18n()
const info = useQuery({
  queryKey: ['admin-system'],
  retry: false,
  queryFn: () => call(api.GET('/api/admin/system')),
})

function when(value: string) {
  return showWhen(value, new Date(), String(t('time.yesterday')))
}

function shown(value: string) {
  return value || t('states.none')
}
</script>

<template>
  <h1 class="mb-4 text-xl font-semibold">{{ t('admin-system.title') }}</h1>
  <AsyncState :pending="info.isPending.value" :error="info.error.value" @retry="info.refetch()">
    <div v-if="info.data.value" class="space-y-4 rounded-lg border border-line bg-white p-4">
      <dl class="grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt class="text-muted">{{ t('admin-system.version') }}</dt>
          <dd>{{ info.data.value.version }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.migration') }}</dt>
          <dd>{{ info.data.value.migrationVersion }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.queued') }}</dt>
          <dd>{{ info.data.value.queued }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.running') }}</dt>
          <dd>{{ info.data.value.running }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.failed') }}</dt>
          <dd>{{ info.data.value.failed }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.disk') }}</dt>
          <dd>{{ t('admin-system.bytes', { n: info.data.value.diskBytes }) }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.publicUrl') }}</dt>
          <dd>{{ shown(info.data.value.publicUrl) }}</dd>
        </div>
        <div>
          <dt class="text-muted">{{ t('admin-system.prototypeUrl') }}</dt>
          <dd>{{ shown(info.data.value.prototypeUrl) }}</dd>
        </div>
      </dl>
      <h2 class="text-base font-medium">{{ t('admin-system.recent') }}</h2>
      <p v-if="info.data.value.recentFailures.length === 0" class="text-sm text-muted">
        {{ t('admin-system.noFailures') }}
      </p>
      <ul v-else class="space-y-2 text-sm">
        <li v-for="item in info.data.value.recentFailures" :key="item.id">
          <span class="text-muted">{{ when(item.at) }}</span>
          {{ item.kind }}
          {{ item.error }}
        </li>
      </ul>
    </div>
  </AsyncState>
</template>
