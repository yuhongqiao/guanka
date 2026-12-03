<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Button from '@/components/ui/button.vue'
import { activityPhrase } from '@/lib/activity'
import { showWhen } from '@/lib/date'

const route = useRoute()
const router = useRouter()
const { t, te } = useI18n()
const project = computed(() => String(route.params.project))
const limit = ref(20)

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

const activity = useQuery({
  queryKey: computed(() => ['projects', project.value, 'activity', route.query, limit.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/activity', {
        params: {
          path: { project: project.value },
          query: {
            userId: typeof route.query.userId === 'string' ? route.query.userId : undefined,
            agentId: typeof route.query.agentId === 'string' ? route.query.agentId : undefined,
            objectType: typeof route.query.object === 'string' ? route.query.object : undefined,
            limit: String(limit.value),
            offset: '0',
          },
        },
      }),
    ),
})

function setFilter(key: 'userId' | 'agentId' | 'object', value: string) {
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
  void router.replace({ query })
}

const canMore = computed(
  () => (activity.data.value?.items.length ?? 0) < (activity.data.value?.total ?? 0),
)
</script>

<template>
  <ListPage :title="t('project-activity.title')" :total="activity.data.value?.total">
    <template #filters>
      <FilterBar
        :clearable="Boolean(route.query.userId || route.query.agentId || route.query.object)"
        @clear="clearFilters"
      >
        <label for="activity-person">
          {{ t('project-activity.person') }}
          <select
            id="activity-person"
            :value="String(route.query.userId ?? '')"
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
            :value="String(route.query.agentId ?? '')"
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
            :value="String(route.query.object ?? '')"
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
      </FilterBar>
    </template>
    <AsyncState
      :pending="activity.isPending.value"
      :error="activity.error.value"
      @retry="activity.refetch()"
    >
      <EmptyState v-if="(activity.data.value?.items.length ?? 0) === 0">
        <p>{{ t('project-activity.empty') }}</p>
      </EmptyState>
      <ul v-else class="space-y-2">
        <li v-for="item in activity.data.value?.items ?? []" :key="item.id">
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
    <template v-if="canMore" #pager>
      <Button variant="ghost" @click="limit += 20">{{ t('actions.more') }}</Button>
    </template>
  </ListPage>
</template>
