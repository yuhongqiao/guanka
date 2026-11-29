<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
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

const canMore = computed(
  () => (activity.data.value?.items.length ?? 0) < (activity.data.value?.total ?? 0),
)
</script>

<template>
  <section class="mx-auto max-w-3xl space-y-4 p-6">
    <h1 class="text-xl font-semibold">{{ t('project-activity.title') }}</h1>
    <div class="flex flex-wrap gap-3 text-sm">
      <label>
        {{ t('project-activity.person') }}
        <select
          :value="String(route.query.userId ?? '')"
          @change="setFilter('userId', ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('project-activity.anyone') }}</option>
          <option v-for="person in people" :key="person.id" :value="person.userId ?? ''">
            {{ person.name }}
          </option>
        </select>
      </label>
      <label>
        {{ t('project-activity.agent') }}
        <select
          :value="String(route.query.agentId ?? '')"
          @change="setFilter('agentId', ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('project-activity.anyone') }}</option>
          <option v-for="agent in agents" :key="agent.id" :value="agent.agentId ?? ''">
            {{ agent.name }}
          </option>
        </select>
      </label>
      <label>
        {{ t('project-activity.object') }}
        <select
          :value="String(route.query.object ?? '')"
          @change="setFilter('object', ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('project-activity.anyone') }}</option>
          <option value="requirement">{{ t('nav.requirements') }}</option>
          <option value="task">{{ t('nav.tasks') }}</option>
          <option value="blocker">{{ t('nav.blockers') }}</option>
          <option value="bug">{{ t('nav.bugs') }}</option>
          <option value="sprint">{{ t('nav.sprints') }}</option>
        </select>
      </label>
    </div>
    <AsyncState
      :pending="activity.isPending.value"
      :error="activity.error.value"
      @retry="activity.refetch()"
    >
      <p v-if="(activity.data.value?.items.length ?? 0) === 0">{{ t('states.empty') }}</p>
      <ul v-else class="space-y-2">
        <li v-for="item in activity.data.value?.items ?? []" :key="item.id">
          {{ item.actorName }} {{ item.label }}
        </li>
      </ul>
      <Button v-if="canMore" variant="ghost" @click="limit += 20">{{ t('actions.more') }}</Button>
    </AsyncState>
  </section>
</template>
