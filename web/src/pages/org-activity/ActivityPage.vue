<script setup lang="ts">
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import { activityPhrase } from '@/lib/activity'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'

const { t, te } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const route = useRoute()
const router = useRouter()
const pageSize = 20
const project = computed(() => String(route.query.project ?? ''))
const userId = computed(() => String(route.query.userId ?? ''))
const from = computed(() => String(route.query.from ?? ''))
const to = computed(() => String(route.query.to ?? ''))

const projects = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})
const users = useQuery({
  queryKey: ['users', 'activity'],
  queryFn: () => call(api.GET('/api/users', { params: { query: { limit: '200', offset: '0' } } })),
})
const client = useQueryClient()
const feedKey = computed(() => [
  'company-activity',
  project.value,
  userId.value,
  from.value,
  to.value,
])
const feed = useInfiniteQuery({
  queryKey: feedKey,
  initialPageParam: 0,
  queryFn: ({ pageParam }) =>
    call(
      api.GET('/api/activity', {
        params: {
          query: {
            project: project.value || undefined,
            userId: userId.value || undefined,
            from: from.value || undefined,
            to: to.value || undefined,
            limit: String(pageSize),
            offset: String(pageParam),
          },
        },
      }),
    ),
  getNextPageParam: (last, pages, lastPageParam) => {
    if (last.items.length === 0) return undefined
    const loaded = pages.reduce((sum, page) => sum + page.items.length, 0)
    return loaded >= last.total ? undefined : Number(lastPageParam) + pageSize
  },
})
// A filter keeps every page it loaded. Drop those pages on the way out, so coming back starts at the first one.
watch(feedKey, (_next, prev) => {
  client.removeQueries({ queryKey: prev, exact: true })
})
const items = computed(() => feed.data.value?.pages.flatMap((page) => page.items) ?? [])
const total = computed(() => feed.data.value?.pages.at(-1)?.total)

function write(next: Record<string, string>) {
  const query: Record<string, string> = {}
  for (const [key, value] of Object.entries({ ...route.query, ...next })) {
    if (typeof value === 'string' && value !== '') query[key] = value
  }
  void router.replace({ query })
}
</script>

<template>
  <ListPage :title="t('org-activity.title')" :total="total">
    <template #filters>
      <FilterBar
        :clearable="project !== '' || userId !== '' || from !== '' || to !== ''"
        @clear="write({ project: '', userId: '', from: '', to: '' })"
      >
        <label for="org-activity-project">
          {{ t('org-activity.project') }}
          <select
            id="org-activity-project"
            :value="project"
            :aria-label="t('org-activity.project')"
            @change="write({ project: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">{{ t('org-activity.allProject') }}</option>
            <option
              v-for="item in projects.data.value?.items ?? []"
              :key="item.code"
              :value="item.code"
            >
              {{ item.name }}
            </option>
          </select>
        </label>
        <label for="org-activity-person">
          {{ t('org-activity.person') }}
          <select
            id="org-activity-person"
            :value="userId"
            :aria-label="t('org-activity.person')"
            @change="write({ userId: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">{{ t('org-activity.allPerson') }}</option>
            <option v-for="item in users.data.value?.items ?? []" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </select>
        </label>
        <label for="org-activity-from">
          {{ t('org-activity.from') }}
          <Input
            id="org-activity-from"
            type="date"
            :model-value="from"
            :max="to || undefined"
            @update:model-value="write({ from: String($event ?? '') })"
          />
        </label>
        <label for="org-activity-to">
          {{ t('org-activity.to') }}
          <Input
            id="org-activity-to"
            type="date"
            :model-value="to"
            :min="from || undefined"
            @update:model-value="write({ to: String($event ?? '') })"
          />
        </label>
      </FilterBar>
    </template>
    <AsyncState
      :pending="feed.isPending.value"
      :error="feed.data.value ? null : feed.error.value"
      :empty="items.length === 0"
      @retry="feed.refetch()"
    >
      <template #empty>
        <p>{{ t('org-activity.empty') }}</p>
      </template>
      <ul class="space-y-2 text-sm">
        <li v-for="item in items" :key="item.id">
          <ActorName :name="item.actorName" :kind="item.actorKind" :owner="item.ownerName" />
          {{ item.project }}
          {{
            activityPhrase(
              item.action,
              item.label,
              (key, values) => String(t(key, values ?? {})),
              te,
              item.note,
            )
          }}
          <time class="text-xs text-muted">{{
            showWhen(item.createdAt, new Date(), t('time.yesterday'))
          }}</time>
        </li>
      </ul>
    </AsyncState>
    <template v-if="feed.hasNextPage.value || feed.isFetchNextPageError.value" #pager>
      <p v-if="feed.isFetchNextPageError.value" role="alert">
        {{ errorText(translate, feed.error.value) }}
        <Button variant="ghost" @click="feed.fetchNextPage()">{{ t('actions.retry') }}</Button>
      </p>
      <Button
        v-else
        variant="ghost"
        :disabled="feed.isFetchingNextPage.value"
        @click="feed.fetchNextPage()"
      >
        {{ feed.isFetchingNextPage.value ? t('states.loading') : t('actions.more') }}
      </Button>
    </template>
  </ListPage>
</template>
