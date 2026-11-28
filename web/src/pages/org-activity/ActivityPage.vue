<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const limit = ref(20)
const project = computed(() => String(route.query.project ?? ''))
const userId = computed(() => String(route.query.userId ?? ''))

const projects = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})
const users = useQuery({
  queryKey: ['users', 'activity'],
  queryFn: () => call(api.GET('/api/users', { params: { query: { limit: '200', offset: '0' } } })),
})
const feed = useQuery({
  queryKey: computed(() => ['company-activity', project.value, userId.value, limit.value]),
  queryFn: () =>
    call(
      api.GET('/api/activity', {
        params: {
          query: {
            project: project.value,
            userId: userId.value,
            limit: String(limit.value),
            offset: '0',
          },
        },
      }),
    ),
})

function write(next: Record<string, string>) {
  void router.replace({ query: { ...route.query, ...next } })
}

const canMore = computed(() => (feed.data.value?.items.length ?? 0) < (feed.data.value?.total ?? 0))
</script>

<template>
  <section class="mx-auto max-w-3xl space-y-4 p-6">
    <h1 class="text-xl font-semibold">{{ t('org-activity.title') }}</h1>
    <div class="flex flex-wrap gap-3 text-sm">
      <label>
        {{ t('org-activity.project') }}
        <select
          :value="project"
          @change="write({ project: ($event.target as HTMLSelectElement).value })"
        >
          <option value="">{{ t('org-activity.any') }}</option>
          <option
            v-for="item in projects.data.value?.items ?? []"
            :key="item.code"
            :value="item.code"
          >
            {{ item.name }}
          </option>
        </select>
      </label>
      <label>
        {{ t('org-activity.person') }}
        <select
          :value="userId"
          @change="write({ userId: ($event.target as HTMLSelectElement).value })"
        >
          <option value="">{{ t('org-activity.any') }}</option>
          <option v-for="item in users.data.value?.items ?? []" :key="item.id" :value="item.id">
            {{ item.name }}
          </option>
        </select>
      </label>
    </div>
    <AsyncState
      :pending="feed.isPending.value"
      :error="feed.error.value"
      :empty="(feed.data.value?.items.length ?? 0) === 0"
      @retry="feed.refetch()"
    >
      <ul class="space-y-2 text-sm">
        <li v-for="item in feed.data.value?.items ?? []" :key="item.id">
          {{ item.actorName }} {{ item.project }} {{ item.label || item.action }}
        </li>
      </ul>
    </AsyncState>
    <Button v-if="canMore" variant="ghost" @click="limit += 20">{{ t('actions.more') }}</Button>
  </section>
</template>
