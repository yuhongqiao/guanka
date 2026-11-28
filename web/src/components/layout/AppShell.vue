<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'

const props = defineProps<{
  me?: { name: string; isAdmin: boolean; globalRole?: string } | null
}>()
const emit = defineEmits<{ logout: [] }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const projectQuery = ref('')
const lookup = ref('')
const lookupNote = ref('')

const project = computed(() => {
  const value = route.params.project
  return typeof value === 'string' ? value : ''
})

const { data: projects } = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
  enabled: computed(() => route.meta.public !== true),
})

const currentName = computed(() => {
  const found = (projects.value?.items ?? []).find((item) => item.code === project.value)
  return found?.name || project.value || t('nav.pickProject')
})

const filtered = computed(() => {
  const needle = projectQuery.value.trim().toLowerCase()
  const items = projects.value?.items ?? []
  if (!needle) return items
  return items.filter(
    (item) => item.name.toLowerCase().includes(needle) || item.code.toLowerCase().includes(needle),
  )
})

const globalRole = computed(() => props.me?.globalRole ?? '')
const canManageOrg = computed(() => props.me?.isAdmin === true || globalRole.value === 'admin')
const canViewOrg = computed(() => canManageOrg.value || globalRole.value === 'manager')

const projectLinks = computed(() => {
  const code = project.value
  if (!code) return []
  return [
    { name: 'board', to: `/projects/${code}` },
    { name: 'backlog', to: `/projects/${code}/backlog` },
    { name: 'requirements', to: `/projects/${code}/requirements` },
    { name: 'tasks', to: `/projects/${code}/tasks` },
    { name: 'bugs', to: `/projects/${code}/bugs` },
    { name: 'tests', to: `/projects/${code}/cases` },
    { name: 'reviews', to: `/projects/${code}/reviews` },
    { name: 'docs', to: `/projects/${code}/docs` },
    { name: 'reports', to: `/projects/${code}/reports` },
    { name: 'versions', to: `/projects/${code}/versions` },
    { name: 'blockers', to: `/projects/${code}/blockers` },
    { name: 'activity', to: `/projects/${code}/activity` },
    { name: 'settings', to: `/projects/${code}/settings` },
  ]
})

async function jump() {
  const text = lookup.value.trim()
  lookupNote.value = ''
  if (text === '') return
  if (!project.value) {
    lookupNote.value = t('nav.lookupNeedProject')
    return
  }
  try {
    const hit = await call(
      api.GET('/api/projects/{project}/lookup', {
        params: { path: { project: project.value }, query: { code: text } },
      }),
    )
    await router.push(hit.path)
  } catch {
    lookupNote.value = t('nav.lookupMiss')
  }
}
</script>

<template>
  <div class="flex min-h-[calc(100vh-3.5rem)]">
    <aside class="w-52 shrink-0 border-r border-neutral-200 bg-white p-3 max-md:w-14">
      <nav class="flex flex-col gap-1 text-sm" :aria-label="t('nav.menu')">
        <RouterLink class="rounded px-2 py-1 hover:bg-neutral-100" to="/my">
          <span class="md:hidden" aria-hidden="true">地</span>
          <span class="max-md:sr-only">{{ t('nav.my') }}</span>
        </RouterLink>
        <RouterLink class="rounded px-2 py-1 hover:bg-neutral-100" to="/portfolio">
          <span class="md:hidden" aria-hidden="true">总</span>
          <span class="max-md:sr-only">{{ t('nav.portfolio') }}</span>
        </RouterLink>
        <template v-if="project">
          <p class="mt-3 px-2 text-xs text-neutral-500 max-md:sr-only">{{ project }}</p>
          <RouterLink
            v-for="link in projectLinks"
            :key="link.name"
            class="rounded px-2 py-1 hover:bg-neutral-100"
            :to="link.to"
          >
            <span class="max-md:sr-only">{{ t(`nav.${link.name}`) }}</span>
            <span class="md:hidden" aria-hidden="true">{{
              t(`nav.${link.name}`).slice(0, 1)
            }}</span>
          </RouterLink>
        </template>
        <template v-if="canViewOrg">
          <p class="mt-3 px-2 text-xs text-neutral-500 max-md:sr-only">{{ t('nav.org') }}</p>
          <RouterLink class="rounded px-2 py-1 hover:bg-neutral-100" to="/org/users">
            <span class="max-md:sr-only">{{ t('nav.users') }}</span>
            <span class="md:hidden" aria-hidden="true">用</span>
          </RouterLink>
          <RouterLink class="rounded px-2 py-1 hover:bg-neutral-100" to="/org/departments">
            <span class="max-md:sr-only">{{ t('nav.departments') }}</span>
            <span class="md:hidden" aria-hidden="true">部</span>
          </RouterLink>
          <RouterLink class="rounded px-2 py-1 hover:bg-neutral-100" to="/org/activity">
            <span class="max-md:sr-only">{{ t('nav.company') }}</span>
            <span class="md:hidden" aria-hidden="true">动</span>
          </RouterLink>
        </template>
        <RouterLink
          v-if="props.me?.isAdmin"
          class="rounded px-2 py-1 hover:bg-neutral-100"
          to="/admin/settings"
        >
          <span class="max-md:sr-only">{{ t('nav.admin') }}</span>
          <span class="md:hidden" aria-hidden="true">后</span>
        </RouterLink>
      </nav>
    </aside>
    <div class="min-w-0 flex-1">
      <div class="flex flex-wrap items-center gap-3 border-b bg-white px-4 py-2 text-sm">
        <details class="relative">
          <summary
            class="cursor-pointer rounded-lg border px-3 py-1.5"
            data-testid="project-switch"
          >
            {{ currentName }}
          </summary>
          <div class="absolute z-10 mt-1 w-64 rounded-lg border bg-white p-2 shadow">
            <input
              v-model="projectQuery"
              class="mb-2 w-full rounded border px-2 py-1"
              type="search"
              :aria-label="t('nav.findProject')"
            />
            <RouterLink
              v-for="item in filtered"
              :key="item.code"
              class="block rounded px-2 py-1 hover:bg-neutral-100"
              :to="`/projects/${item.code}`"
            >
              {{ item.name }}
            </RouterLink>
          </div>
        </details>
        <form class="flex items-center gap-2" @submit.prevent="jump">
          <input
            v-model="lookup"
            class="rounded-lg border px-3 py-1.5"
            data-testid="lookup"
            :placeholder="t('nav.lookupPlaceholder')"
            :aria-label="t('nav.lookup')"
          />
        </form>
        <p v-if="lookupNote" role="status">{{ lookupNote }}</p>
        <span class="flex-1" />
        <RouterLink to="/notifications" :aria-label="t('nav.bell')">{{ t('nav.bell') }}</RouterLink>
        <details v-if="props.me" class="relative">
          <summary class="cursor-pointer">{{ props.me.name }}</summary>
          <div class="absolute z-10 mt-1 rounded-lg border bg-white p-2 shadow">
            <RouterLink class="block px-2 py-1" to="/profile">{{ t('nav.profile') }}</RouterLink>
            <RouterLink class="block px-2 py-1" to="/profile#password">{{
              t('nav.password')
            }}</RouterLink>
            <button type="button" class="block w-full px-2 py-1 text-left" @click="emit('logout')">
              {{ t('actions.logout') }}
            </button>
          </div>
        </details>
      </div>
      <p class="sr-only" data-testid="shell-path">{{ route.fullPath }}</p>
      <slot />
    </div>
  </div>
</template>
