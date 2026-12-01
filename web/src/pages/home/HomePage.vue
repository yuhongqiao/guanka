<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'

// Example page: server state always goes through TanStack Query and the typed client.
const { t } = useI18n()
const { data, error, isPending } = useQuery({
  queryKey: ['meta', 'phases'],
  queryFn: () => call(api.GET('/api/meta/phases')),
})
</script>

<template>
  <section class="mx-auto max-w-3xl p-6">
    <h1 class="text-2xl font-semibold">{{ t('home.title') }}</h1>
    <p class="mt-1 text-sm text-neutral-500">{{ t('home.subtitle') }}</p>
    <div v-if="isPending" class="mt-6">
      <AsyncState :pending="true" :error="null" />
    </div>
    <p v-else-if="error" class="mt-6 text-red-600">
      {{ t('home.failed', { message: error.message }) }}
    </p>
    <ol v-else-if="data" class="mt-6 flex flex-wrap items-center gap-2">
      <li
        v-for="phase in data.phases"
        :key="phase.key"
        class="rounded-md border bg-white px-3 py-1.5"
        data-testid="phase"
      >
        {{ t(`phase.${phase.key}`) }}
      </li>
    </ol>
  </section>
</template>
