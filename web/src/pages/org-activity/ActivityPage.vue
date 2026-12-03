<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import { activityPhrase } from '@/lib/activity'
import { showWhen } from '@/lib/date'
import Button from '@/components/ui/button.vue'

const { t, te } = useI18n()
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
  const query: Record<string, string> = {}
  for (const [key, value] of Object.entries({ ...route.query, ...next })) {
    if (typeof value === 'string' && value !== '') query[key] = value
  }
  void router.replace({ query })
}

const canMore = computed(() => (feed.data.value?.items.length ?? 0) < (feed.data.value?.total ?? 0))
</script>

<template>
  <ListPage :title="t('org-activity.title')" :total="feed.data.value?.total">
    <template #filters>
      <FilterBar
        :clearable="project !== '' || userId !== ''"
        @clear="write({ project: '', userId: '' })"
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
      </FilterBar>
    </template>
    <AsyncState
      :pending="feed.isPending.value"
      :error="feed.error.value"
      :empty="(feed.data.value?.items.length ?? 0) === 0"
      @retry="feed.refetch()"
    >
      <template #empty>
        <p>{{ t('org-activity.empty') }}</p>
      </template>
      <ul class="space-y-2 text-sm">
        <li v-for="item in feed.data.value?.items ?? []" :key="item.id">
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
    <template v-if="canMore" #pager>
      <Button variant="ghost" @click="limit += 20">{{ t('actions.more') }}</Button>
    </template>
  </ListPage>
</template>
