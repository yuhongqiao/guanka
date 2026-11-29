<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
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
const switcher = ref<HTMLDetailsElement | null>(null)
const switcherOpen = ref(false)
const account = ref<HTMLDetailsElement | null>(null)

const project = computed(() => {
  const value = route.params.project
  return typeof value === 'string' ? value : ''
})

const { data: projects } = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
  enabled: computed(() => route.meta.public !== true),
})

const { data: openBugs } = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'bugs',
    { assignee: 'me', status: 'active' },
  ]),
  enabled: computed(() => project.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/bugs', {
        params: {
          path: { project: project.value },
          query: { assignee: 'me', status: 'active', limit: '1' },
        },
      }),
    ),
})

const { data: pendingReviews } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'reviews', { mine: 'true' }]),
  enabled: computed(() => project.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: { path: { project: project.value }, query: { mine: 'true' } },
      }),
    ),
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
const initial = computed(() => (props.me?.name ?? '?').slice(0, 1))

const projectLinks = computed(() => {
  const code = project.value
  if (!code) return []
  return [
    { name: 'board', to: `/projects/${code}`, exact: true },
    { name: 'backlog', to: `/projects/${code}/backlog`, exact: false },
    { name: 'requirements', to: `/projects/${code}/requirements`, exact: false },
    { name: 'sprints', to: `/projects/${code}/sprints`, exact: false },
    { name: 'tasks', to: `/projects/${code}/tasks`, exact: false },
    { name: 'bugs', to: `/projects/${code}/bugs`, exact: false },
    { name: 'tests', to: `/projects/${code}/cases`, exact: false },
    { name: 'reviews', to: `/projects/${code}/reviews`, exact: false },
    { name: 'docs', to: `/projects/${code}/docs`, exact: false },
    { name: 'reports', to: `/projects/${code}/reports`, exact: false },
    { name: 'versions', to: `/projects/${code}/versions`, exact: false },
    { name: 'blockers', to: `/projects/${code}/blockers`, exact: false },
    { name: 'activity', to: `/projects/${code}/activity`, exact: false },
    { name: 'settings', to: `/projects/${code}/settings`, exact: false },
  ]
})

const icons: Record<string, string> = {
  my: 'M4 10.5 12 4l8 6.5V20a1 1 0 0 1-1 1h-5v-6H10v6H5a1 1 0 0 1-1-1v-9.5Z',
  portfolio: 'M4 4h7v7H4V4Zm9 0h7v7h-7V4ZM4 13h7v7H4v-7Zm9 0h7v7h-7v-7Z',
  board: 'M4 4h4v16H4V4Zm6 0h4v10h-4V4Zm6 0h4v7h-4V4Z',
  backlog: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01',
  requirements: 'M7 3h7l5 5v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Zm7 0v5h5',
  sprints: 'M5 5h14v14H5V5Zm0 4h14M9 3v4M15 3v4',
  tasks:
    'M9 11.5 11.2 14 15.5 9M6 4h12a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1Z',
  bugs: 'M12 14a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm-6-4H4m16 0h-2M7 7 5.5 5.5M17 7l1.5-1.5M7 17l-1.5 1.5M17 17l1.5 1.5',
  tests: 'M8 4h8v3a4 4 0 0 1-8 0V4Zm-2 1H5m14 0h-1M9 14h6M9 18h4',
  reviews: 'M5 4h14v12H8l-3 3V4Z',
  docs: 'M6 4h9a3 3 0 0 1 3 3v13H9a3 3 0 0 0-3 3V4Zm0 16a3 3 0 0 1 3-3h9',
  reports: 'M4 19V5m0 14h16M8 16v-4m4 4V8m4 8v-6',
  versions: 'M12 3 4 7l8 4 8-4-8-4Zm-8 7 8 4 8-4M4 17l8 4 8-4',
  blockers: 'M12 4 3 19h18L12 4Zm0 6v4m0 2h.01',
  activity: 'M3 12h4l2-5 4 10 2-5h6',
  settings: 'M4 7h16M4 12h16M4 17h10',
  users: 'M12 12a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM5 20a7 7 0 0 1 14 0',
  departments: 'M4 20V8l8-4 8 4v12M9 20v-5h6v5',
  company: 'M4 12h16M12 4a14 14 0 0 1 0 16M12 4a14 14 0 0 0 0 16M4 8h16M4 16h16',
  admin: 'M12 3 5 6v6c0 4.2 2.8 7.2 7 9 4.2-1.8 7-4.8 7-9V6l-7-3Z',
}

function isOn(to: string, exact = false) {
  if (exact) return route.path === to
  return route.path === to || route.path.startsWith(`${to}/`)
}

function closeMenus() {
  if (switcher.value) switcher.value.open = false
  if (account.value) account.value.open = false
}

function onSwitcherToggle(event: Event) {
  const details = event.currentTarget
  switcherOpen.value = details instanceof HTMLDetailsElement && details.open
}

function onDocumentClick(event: MouseEvent) {
  const target = event.target
  if (!(target instanceof Node)) return
  if (switcher.value && !switcher.value.contains(target)) switcher.value.open = false
  if (account.value && !account.value.contains(target)) account.value.open = false
}

watch(() => route.fullPath, closeMenus)
onMounted(() => document.addEventListener('click', onDocumentClick))
onUnmounted(() => document.removeEventListener('click', onDocumentClick))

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
    lookup.value = ''
    await router.push(hit.path)
  } catch {
    lookupNote.value = t('nav.lookupMiss')
  }
}
</script>

<template>
  <div class="contents">
    <aside class="app-side">
      <RouterLink class="brand" to="/my">
        <span class="brand-mark" aria-hidden="true">关</span>
        <span>{{ t('app.name') }}</span>
      </RouterLink>
      <nav class="side-nav" :aria-label="t('nav.menu')">
        <RouterLink class="side-link" :class="{ 'side-link-on': isOn('/my', true) }" to="/my">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.my" /></svg>
          {{ t('nav.my') }}
        </RouterLink>
        <RouterLink
          class="side-link"
          :class="{ 'side-link-on': isOn('/portfolio', true) }"
          to="/portfolio"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.portfolio" /></svg>
          {{ t('nav.portfolio') }}
        </RouterLink>
        <template v-if="project">
          <p class="side-label">{{ currentName }}</p>
          <div v-for="link in projectLinks" :key="link.name" class="side-row">
            <RouterLink
              class="side-link"
              :class="{ 'side-link-on': isOn(link.to, link.exact) && route.query.mine !== '1' }"
              :to="link.to"
            >
              <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons[link.name]" /></svg>
              <span class="min-w-0 flex-1 truncate">{{ t(`nav.${link.name}`) }}</span>
            </RouterLink>
            <RouterLink
              v-if="link.name === 'bugs'"
              class="side-count"
              :class="{
                'side-count-on': route.query.assignee === 'me' && route.query.status === 'active',
                'sr-only': (openBugs?.total ?? 0) === 0,
              }"
              :to="{
                path: `/projects/${project}/bugs`,
                query: { assignee: 'me', status: 'active' },
              }"
              :aria-label="t('bugs.openMine', { count: openBugs?.total ?? 0 })"
              data-testid="open-bugs"
            >
              {{ openBugs?.total ?? 0 }}
            </RouterLink>
            <RouterLink
              v-if="link.name === 'reviews'"
              class="side-count"
              :class="{
                'side-count-on': route.query.mine === '1',
                'sr-only': (pendingReviews?.total ?? 0) === 0 && route.query.mine !== '1',
              }"
              :to="{ path: `/projects/${project}/reviews`, query: { mine: '1' } }"
              :aria-label="t('reviews.pending', { count: pendingReviews?.total ?? 0 })"
              data-testid="pending-reviews"
            >
              {{ pendingReviews?.total ?? 0 }}
            </RouterLink>
          </div>
        </template>
        <template v-if="canViewOrg">
          <p class="side-label">{{ t('nav.org') }}</p>
          <RouterLink
            class="side-link"
            :class="{ 'side-link-on': isOn('/org/users') }"
            to="/org/users"
          >
            <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.users" /></svg>
            {{ t('nav.users') }}
          </RouterLink>
          <RouterLink
            class="side-link"
            :class="{ 'side-link-on': isOn('/org/departments') }"
            to="/org/departments"
          >
            <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.departments" /></svg>
            {{ t('nav.departments') }}
          </RouterLink>
          <RouterLink
            class="side-link"
            :class="{ 'side-link-on': isOn('/org/activity') }"
            to="/org/activity"
          >
            <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.company" /></svg>
            {{ t('nav.company') }}
          </RouterLink>
        </template>
        <RouterLink
          v-if="props.me?.isAdmin"
          class="side-link"
          :class="{ 'side-link-on': isOn('/admin') }"
          to="/admin/settings"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons.admin" /></svg>
          {{ t('nav.admin') }}
        </RouterLink>
      </nav>
    </aside>
    <div class="app-toolbar">
      <details ref="switcher" class="menu" @toggle="onSwitcherToggle">
        <summary class="menu-trigger" data-testid="project-switch">
          <span class="truncate">{{ currentName }}</span>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
        </summary>
        <div v-if="switcherOpen" class="menu-panel w-72">
          <input
            v-model="projectQuery"
            class="menu-search"
            type="search"
            :aria-label="t('nav.findProject')"
            :placeholder="t('nav.findProject')"
          />
          <RouterLink
            v-for="item in filtered"
            :key="item.code"
            class="menu-item"
            :to="`/projects/${item.code}`"
          >
            <span>{{ item.name }}</span>
            <span class="text-xs text-neutral-400">{{ item.code }}</span>
          </RouterLink>
          <p v-if="filtered.length === 0" class="px-2 py-3 text-sm text-neutral-500">
            {{ t('states.empty') }}
          </p>
          <RouterLink class="menu-item menu-foot" to="/projects">{{
            t('nav.portfolio')
          }}</RouterLink>
        </div>
      </details>
      <form class="lookup" @submit.prevent="jump">
        <input
          v-model="lookup"
          data-testid="lookup"
          :placeholder="t('nav.lookupPlaceholder')"
          :aria-label="t('nav.lookup')"
          @input="lookupNote = ''"
        />
        <p v-if="lookupNote" class="lookup-note" role="status">{{ lookupNote }}</p>
      </form>
      <span class="flex-1" />
      <RouterLink class="icon-button" to="/notifications" :aria-label="t('nav.bell')">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M6 9a6 6 0 1 1 12 0c0 5 2 6 2 6H4s2-1 2-6Zm4 9a2 2 0 0 0 4 0" />
        </svg>
      </RouterLink>
      <details v-if="props.me" ref="account" class="menu">
        <summary class="account-trigger">
          <span class="avatar" aria-hidden="true">{{ initial }}</span>
          <span class="max-sm:hidden">{{ props.me.name }}</span>
        </summary>
        <div class="menu-panel right-0 w-44">
          <RouterLink class="menu-item" to="/profile">{{ t('nav.profile') }}</RouterLink>
          <RouterLink class="menu-item" to="/profile#password">{{ t('nav.password') }}</RouterLink>
          <button type="button" class="menu-item w-full text-left" @click="emit('logout')">
            {{ t('actions.logout') }}
          </button>
        </div>
      </details>
    </div>
    <div class="app-main">
      <p class="sr-only" data-testid="shell-path">{{ route.fullPath }}</p>
      <slot />
    </div>
  </div>
</template>
