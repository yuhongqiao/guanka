<script setup lang="ts">
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import { activityPhrase } from '@/lib/activity'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'

const route = useRoute()
const router = useRouter()
const { t, te } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const pageSize = 20

function queryText(key: string) {
  const value = route.query[key]
  return typeof value === 'string' ? value : ''
}

const members = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})
const people = computed(() =>
  (members.data.value?.items ?? []).filter((item) => item.kind === 'human'),
)
const agents = computed(() =>
  (members.data.value?.items ?? []).filter((item) => item.kind === 'agent'),
)

const client = useQueryClient()
const activityKey = computed(() => [
  'projects',
  project.value,
  'activity',
  queryText('userId'),
  queryText('agentId'),
  queryText('object'),
  queryText('from'),
  queryText('to'),
])
const activity = useInfiniteQuery({
  queryKey: activityKey,
  initialPageParam: 0,
  queryFn: ({ pageParam }) =>
    call(
      api.GET('/api/projects/{project}/activity', {
        params: {
          path: { project: project.value },
          query: {
            userId: queryText('userId') || undefined,
            agentId: queryText('agentId') || undefined,
            objectType: queryText('object') || undefined,
            from: queryText('from') || undefined,
            to: queryText('to') || undefined,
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
watch(activityKey, (_next, prev) => {
  client.removeQueries({ queryKey: prev, exact: true })
})
const items = computed(() => activity.data.value?.pages.flatMap((page) => page.items) ?? [])
const total = computed(() => activity.data.value?.pages.at(-1)?.total)

function setFilter(key: 'userId' | 'agentId' | 'object' | 'from' | 'to', value: string) {
  const query = { ...route.query }
  if (value) query[key] = value
  else delete query[key]
  void router.replace({ query })
}

function clearFilters() {
  const query = { ...route.query }
  delete query.userId
  delete query.agentId
  delete query.object
  delete query.from
  delete query.to
  void router.replace({ query })
}

const filtered = computed(() =>
  Boolean(
    route.query.userId ||
    route.query.agentId ||
    route.query.object ||
    route.query.from ||
    route.query.to,
  ),
)
</script>

<template>
  <ListPage :title="t('project-activity.title')" :total="total">
    <template #filters>
      <FilterBar :clearable="filtered" @clear="clearFilters">
        <label for="activity-person">
          {{ t('project-activity.person') }}
          <select
            id="activity-person"
            :value="queryText('userId')"
            :aria-label="t('project-activity.person')"
            @change="setFilter('userId', ($event.target as HTMLSelectElement).value)"
          >
            <option value="">{{ t('project-activity.allPerson') }}</option>
            <option v-for="person in people" :key="person.id" :value="person.userId ?? ''">
              {{ person.name }}
            </option>
          </select>
        </label>
        <label for="activity-agent">
          {{ t('project-activity.agent') }}
          <select
            id="activity-agent"
            :value="queryText('agentId')"
            @change="setFilter('agentId', ($event.target as HTMLSelectElement).value)"
          >
            <option value="">{{ t('project-activity.allAgent') }}</option>
            <option v-for="agent in agents" :key="agent.id" :value="agent.agentId ?? ''">
              {{ agent.name }}
            </option>
          </select>
        </label>
        <label for="activity-object">
          {{ t('project-activity.object') }}
          <select
            id="activity-object"
            :value="queryText('object')"
            @change="setFilter('object', ($event.target as HTMLSelectElement).value)"
          >
            <option value="">{{ t('project-activity.allObject') }}</option>
            <option value="requirement">{{ t('nav.requirements') }}</option>
            <option value="task">{{ t('nav.tasks') }}</option>
            <option value="blocker">{{ t('nav.blockers') }}</option>
            <option value="bug">{{ t('nav.bugs') }}</option>
            <option value="sprint">{{ t('nav.sprints') }}</option>
          </select>
        </label>
        <label for="activity-from">
          {{ t('project-activity.from') }}
          <Input
            id="activity-from"
            type="date"
            :model-value="queryText('from')"
            :max="queryText('to') || undefined"
            @update:model-value="setFilter('from', String($event ?? ''))"
          />
        </label>
        <label for="activity-to">
          {{ t('project-activity.to') }}
          <Input
            id="activity-to"
            type="date"
            :model-value="queryText('to')"
            :min="queryText('from') || undefined"
            @update:model-value="setFilter('to', String($event ?? ''))"
          />
        </label>
      </FilterBar>
    </template>
    <AsyncState
      :pending="activity.isPending.value"
      :error="activity.data.value ? null : activity.error.value"
      @retry="activity.refetch()"
    >
      <EmptyState v-if="items.length === 0">
        <p>{{ t('project-activity.empty') }}</p>
      </EmptyState>
      <ul v-else class="space-y-2">
        <li v-for="item in items" :key="item.id">
          <ActorName :name="item.actorName" :kind="item.actorKind" :owner="item.ownerName" />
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
    <template v-if="activity.hasNextPage.value || activity.isFetchNextPageError.value" #pager>
      <p v-if="activity.isFetchNextPageError.value" role="alert">
        {{ errorText(translate, activity.error.value) }}
        <Button variant="ghost" @click="activity.fetchNextPage()">{{ t('actions.retry') }}</Button>
      </p>
      <Button
        v-else
        variant="ghost"
        :disabled="activity.isFetchingNextPage.value"
        @click="activity.fetchNextPage()"
      >
        {{ activity.isFetchingNextPage.value ? t('states.loading') : t('actions.more') }}
      </Button>
    </template>
  </ListPage>
</template>
