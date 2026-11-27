<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import Select from '@/components/ui/select.vue'

const props = defineProps<{ code: string }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const { data: projects } = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})

const { data: pending } = useQuery({
  queryKey: computed(() => ['projects', props.code, 'reviews', { mine: 'true' }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: { path: { project: props.code }, query: { mine: 'true' } },
      }),
    ),
})

const current = computed(() => projects.value?.items.find((item) => item.code === props.code))
const pendingNavOn = computed(() => route.name === 'reviews' && route.query.mine === '1')
const reviewNavOn = computed(() => {
  const base = `/projects/${props.code}/reviews`
  return route.path === base || route.path.startsWith(`${base}/`)
})

function goProject(next: string) {
  if (next && next !== props.code) void router.push(`/projects/${next}`)
}
</script>

<template>
  <div class="border-b border-neutral-200 bg-white">
    <div class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-6 py-3">
      <div class="flex items-center gap-3">
        <label>
          <span class="sr-only">{{ t('board.switchProject') }}</span>
          <Select class="min-w-40" :model-value="code" @update:model-value="goProject">
            <option v-for="item in projects?.items ?? []" :key="item.code" :value="item.code">
              {{ item.name }}
            </option>
          </Select>
        </label>
        <span
          v-if="current"
          class="rounded-full bg-neutral-100 px-2.5 py-1 text-xs text-neutral-600"
        >
          {{ t(`role.${current.myRole ?? 'guest'}`) }}
        </span>
      </div>
      <nav class="flex flex-wrap gap-1 rounded-full bg-neutral-100 p-1">
        <RouterLink
          class="nav-link"
          active-class=""
          exact-active-class="nav-link-on"
          :to="`/projects/${code}`"
          >{{ t('board.nav') }}</RouterLink
        >
        <RouterLink
          class="nav-link"
          active-class="nav-link-on"
          :to="`/projects/${code}/versions`"
          >{{ t('versions.nav') }}</RouterLink
        >
        <RouterLink
          class="nav-link"
          :class="{ 'nav-link-on': reviewNavOn && !pendingNavOn }"
          :to="`/projects/${code}/reviews`"
          >{{ t('reviews.nav') }}</RouterLink
        >
        <RouterLink
          class="nav-link"
          :class="{ 'nav-link-on': pendingNavOn }"
          :to="{ path: `/projects/${code}/reviews`, query: { mine: '1' } }"
          data-testid="pending-reviews"
        >
          {{ t('reviews.pending', { count: pending?.total ?? 0 }) }}
        </RouterLink>
        <RouterLink
          class="nav-link"
          active-class="nav-link-on"
          :to="`/projects/${code}/settings`"
          >{{ t('project-settings.nav') }}</RouterLink
        >
      </nav>
    </div>
    <div v-if="$slots.default" class="mx-auto max-w-6xl px-6 pb-3">
      <slot />
    </div>
    <p v-if="route.query.version" class="sr-only">{{ route.query.version }}</p>
  </div>
</template>
