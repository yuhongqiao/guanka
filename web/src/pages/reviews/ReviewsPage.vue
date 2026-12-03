<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import { showWhen } from '@/lib/date'
import { projectWritable } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const mine = computed(() => route.query.mine === '1')
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})

const {
  data: reviews,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'reviews', { mine: mine.value }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: { path: { project: project.value }, query: mine.value ? { mine: 'true' } : {} },
      }),
    ),
})

const views = computed(() => [
  { id: 'all', label: t('reviews.all') },
  { id: 'mine', label: t('reviews.mine') },
])

function setView(next: string) {
  void router.replace({ query: next === 'mine' ? { mine: '1' } : {} })
}
</script>

<template>
  <ListPage
    :title="t('reviews.title')"
    :total="reviews?.total"
    :views="views"
    :view="mine ? 'mine' : 'all'"
    @update:view="setView"
  >
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="!reviews?.items.length"
      @retry="refetch()"
    >
      <template #empty>
        <p>
          {{ projectWritable(projectInfo?.status) ? t('reviews.empty') : t('reviews.emptyQuiet') }}
        </p>
        <RouterLink
          v-if="projectWritable(projectInfo?.status)"
          class="go-person"
          :to="`/projects/${project}`"
          >{{ t('board.request') }}</RouterLink
        >
      </template>
      <ul class="divide-y rounded-lg border border-line bg-white">
        <li v-for="item in reviews?.items ?? []" :key="item.id">
          <RouterLink class="block px-4 py-3" :to="`/projects/${project}/reviews/${item.id}`">
            <span class="font-medium">{{ item.version }} · {{ t(`phase.${item.phase}`) }}</span>
            <span class="status ml-2" :data-status="item.status">{{
              t(`reviewStatus.${item.status}`)
            }}</span>
            <span class="mt-1 block text-sm text-muted">
              <ActorName
                :name="item.applicantName"
                :kind="item.applicantKind"
                :owner="item.ownerName"
              />
              {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
  </ListPage>
</template>
