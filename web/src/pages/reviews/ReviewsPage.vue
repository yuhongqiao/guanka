<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import { showDate } from '@/lib/date'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const mine = computed(() => route.query.mine === '1')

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

function toggle() {
  void router.replace({ query: mine.value ? {} : { mine: '1' } })
}
</script>

<template>
  <ProjectHeader :code="project" />
  <section class="mx-auto max-w-4xl space-y-4 p-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-semibold">{{ t('reviews.title') }}</h1>
      <button type="button" class="text-sm underline" @click="toggle">
        {{ mine ? t('reviews.all') : t('reviews.mine') }}
      </button>
    </div>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="!reviews?.items.length"
      @retry="refetch()"
    >
      <ul class="divide-y rounded-lg border bg-white">
        <li v-for="item in reviews?.items ?? []" :key="item.id">
          <RouterLink
            class="block px-4 py-3 hover:bg-neutral-50"
            :to="`/projects/${project}/reviews/${item.id}`"
          >
            <span class="font-medium">{{ item.version }} · {{ t(`phase.${item.phase}`) }}</span>
            <span class="ml-2 text-sm">{{ t(`reviewStatus.${item.status}`) }}</span>
            <span class="mt-1 block text-sm text-neutral-500">
              <ActorName
                :name="item.applicantName"
                :kind="item.applicantKind"
                :owner="item.ownerName"
              />
              {{ showDate(item.createdAt) }}
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
  </section>
</template>
