<script setup lang="ts">
import {
  Plus,
  Bug,
  ClipboardList,
  FilePlus2,
  Sparkles,
  GitPullRequest,
  Search,
  ChevronDown,
  PanelLeftClose,
  PanelLeftOpen,
} from '@lucide/vue'
import { canReportBug, canPlanRequirements, canWork, projectWritable } from '@/lib/phases'
import { useQuery } from '@tanstack/vue-query'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import { productName } from '@/lib/brand'
import { useWorkbenchReturn } from '@/lib/work-list'
import BrandMark from '@/components/BrandMark.vue'
import EmptyState from '@/components/EmptyState.vue'
import LineIcon from '@/components/LineIcon.vue'
import NotificationBell from '@/pages/notifications/NotificationBell.vue'

const props = defineProps<{
  me?: {
    id: string
    name: string
    isAdmin: boolean
    globalRole?: string
    mustChangePassword?: boolean
  } | null
  brand?: string
}>()
const brandName = computed(() => productName(props.brand, String(t('app.name'))))
const emit = defineEmits<{ logout: [] }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const projectQuery = ref('')
const lookup = ref('')
const lookupNote = ref('')
const switcher = ref<HTMLDetailsElement | null>(null)
const switcherOpen = ref(false)
const quick = ref<HTMLDetailsElement | null>(null)
const quickOpen = ref(false)
const account = ref<HTMLDetailsElement | null>(null)
const help = ref<HTMLDetailsElement | null>(null)
const bell = ref<HTMLDetailsElement | null>(null)
const bellOpen = ref(false)
const lookupInput = ref<HTMLInputElement | null>(null)
const collapsed = ref(localStorage.getItem('guanka.nav') === 'icons')
const navOpen = ref(false)
const closedGroups = ref<string[]>(readGroups())

const { data: projects } = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
  enabled: computed(() => route.meta.public !== true),
})
const project = computed(() => {
  if (route.name === 'my') {
    const items = projects.value?.items ?? []
    const code = route.query.project
    if (!code && items.length === 1) return items[0]!.code
    return items.find((item) => item.code === code)?.code ?? ''
  }
  const value = route.params.project
  return typeof value === 'string' ? value : ''
})
const projectRecord = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  enabled: computed(() => project.value !== '' && route.meta.public !== true),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const projectMissing = computed(() => {
  const err = projectRecord.error.value
  return err instanceof ApiError && err.status === 404
})
const previousQueue = useWorkbenchReturn()
const workbenchLink = computed(() => {
  if (projectMissing.value) return '/my'
  if (route.name === 'my') return route.fullPath
  if (!project.value) return '/my'
  return previousQueue.value ?? { name: 'my', query: { project: project.value } }
})
const readonlyText = computed(() => {
  if (projectMissing.value) return ''
  const status = projectRecord.data.value?.status
  if (status === 'closed') return t('nav.readonlyClosed')
  if (status === 'paused') return t('nav.readonlyPaused')
  return ''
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
  if (projectMissing.value) return t('nav.pickProject')
  const found = (projects.value?.items ?? []).find((item) => item.code === project.value)
  return found?.name || project.value || t('nav.pickProject')
})

const recent = ref(readRecent())

const filtered = computed(() => {
  const needle = projectQuery.value.trim().toLowerCase()
  const items = [...(projects.value?.items ?? [])]
  items.sort((left, right) => rank(left.code) - rank(right.code))
  if (!needle) return items
  return items.filter(
    (item) => item.name.toLowerCase().includes(needle) || item.code.toLowerCase().includes(needle),
  )
})

const globalRole = computed(() => props.me?.globalRole ?? '')
const canViewOrg = computed(
  () =>
    props.me?.isAdmin === true || globalRole.value === 'admin' || globalRole.value === 'manager',
)
const canViewAdmin = computed(() => props.me?.isAdmin === true || globalRole.value === 'admin')
const initial = computed(() => (props.me?.name ?? '?').slice(0, 1))

type Item = { name: string; to: string; exact: boolean; icon: string; count?: 'bugs' | 'reviews' }
type Group = { id: string; label?: string; items: Item[] }

const projectGroups = computed<Group[]>(() => {
  const code = project.value
  if (!code) return []
  const link = (
    name: string,
    path: string,
    icon: string,
    exact = false,
    count?: Item['count'],
  ): Item => ({
    name,
    to: path,
    exact,
    icon,
    count,
  })
  return [
    { id: 'board', items: [link('board', `/projects/${code}`, 'board', true)] },
    {
      id: 'plan',
      label: t('nav.groupPlan'),
      items: [
        ...((projects.value?.items ?? []).find((item) => item.code === code)?.onboarding
          ? [link('onboarding', `/projects/${code}/onboarding`, 'onboarding')]
          : []),

        link('requirements', `/projects/${code}/requirements`, 'requirements'),
        link('versions', `/projects/${code}/versions`, 'versions'),
        link('plan', `/projects/${code}/plan`, 'plan'),
        link('sprints', `/projects/${code}/sprints`, 'sprints'),
      ],
    },
    {
      id: 'build',
      label: t('nav.groupBuild'),
      items: [
        link('bugs', `/projects/${code}/bugs`, 'bugs', false, 'bugs'),
        link('cases', `/projects/${code}/cases`, 'cases'),
        link('runs', `/projects/${code}/test-runs`, 'runs'),
      ],
    },
    {
      id: 'accept',
      label: t('nav.groupAccept'),
      items: [
        link('reviews', `/projects/${code}/reviews`, 'reviews', false, 'reviews'),
        link('delivery', `/projects/${code}/delivery`, 'delivery'),
      ],
    },
    {
      id: 'library',
      label: t('nav.groupLibrary'),
      items: [
        link('masterDocs', `/projects/${code}/master-docs`, 'master'),
        link('docs', `/projects/${code}/docs`, 'docs'),
        link('dependencies', `/projects/${code}/dependencies`, 'dependencies'),
        link('environments', `/projects/${code}/environments`, 'environments'),
      ],
    },
    {
      id: 'track',
      label: t('nav.groupTrack'),
      items: [
        link('blockers', `/projects/${code}/blockers`, 'blockers'),
        link('activity', `/projects/${code}/activity`, 'activity'),
      ],
    },
    { id: 'settings', items: [link('settings', `/projects/${code}/settings`, 'settings')] },
  ]
})

const entries = computed(() => {
  const value = projectRecord.data.value
  if (!value || !projectWritable(value.status) || !canReportBug(value.myRole)) return []
  const bug = { kind: 'bug', path: 'bugs', title: t('nav.bugs'), icon: Bug, style: 'text-danger' }
  if (!canPlanRequirements(value.myRole)) return [bug]
  return [
    {
      kind: 'requirement',
      path: 'requirements',
      title: t('nav.requirements'),
      icon: FilePlus2,
      style: 'text-primary',
    },
    bug,
    {
      kind: 'improvement',
      path: 'requirements',
      title: t('nav.improvement'),
      icon: Sparkles,
      style: 'text-success',
    },
    {
      kind: 'change',
      path: 'requirements',
      title: t('requirement.change'),
      icon: GitPullRequest,
      style: 'text-warning',
    },
    {
      kind: 'task',
      path: 'tasks',
      title: t('nav.tasks'),
      icon: ClipboardList,
      style: 'text-muted',
    },
  ].filter((e) => e.kind !== 'task' || canWork(value.myRole))
})
function entryTo(path: string, create: string) {
  const target = `/projects/${project.value}/${path}`
  const query = route.path === target ? route.query : {}
  const requirement = path === 'bugs' && route.name === 'requirement' ? route.params.req : undefined
  return { path: target, query: { ...query, ...(requirement ? { requirement } : {}), create } }
}
function readRecent() {
  return (localStorage.getItem('guanka.recent') ?? '').split(',').filter(Boolean)
}

function readGroups() {
  try {
    const raw = JSON.parse(localStorage.getItem('guanka.groups') ?? '[]') as unknown
    return Array.isArray(raw) ? raw.filter((item) => typeof item === 'string') : []
  } catch {
    return []
  }
}

function rank(code: string) {
  const index = recent.value.indexOf(code)
  return index === -1 ? recent.value.length : index
}

function remember(code: string) {
  const next = [code, ...recent.value.filter((item) => item !== code)].slice(0, 8)
  recent.value = next
  localStorage.setItem('guanka.recent', next.join(','))
}

function isOn(to: string, exact = false) {
  if (exact) return route.path === to
  if (route.name === 'backlog' && to.endsWith('/requirements')) return true
  if (route.path === to || route.path.startsWith(`${to}/`)) return true
  return to.endsWith('/docs') && route.path.includes('/repo-docs')
}

function groupOpen(id: string) {
  return !closedGroups.value.includes(id)
}

function toggleGroup(id: string) {
  closedGroups.value = groupOpen(id)
    ? [...closedGroups.value, id]
    : closedGroups.value.filter((item) => item !== id)
  localStorage.setItem('guanka.groups', JSON.stringify(closedGroups.value))
}

function toggleCollapsed() {
  collapsed.value = !collapsed.value
  localStorage.setItem('guanka.nav', collapsed.value ? 'icons' : 'full')
}

function toggleLocale() {
  locale.value = locale.value === 'zh-CN' ? 'en' : 'zh-CN'
}

function closeMenus() {
  navOpen.value = false
  if (switcher.value) switcher.value.open = false
  if (account.value) account.value.open = false
  if (quick.value) quick.value.open = false
  if (help.value) help.value.open = false
  if (bell.value) bell.value.open = false
}

function onMenuToggle(event: Event) {
  const details = event.currentTarget
  if (!(details instanceof HTMLDetailsElement)) return
  if (details === switcher.value) switcherOpen.value = details.open
  if (details === quick.value) quickOpen.value = details.open
  if (details === bell.value) bellOpen.value = details.open
  if (details.open) {
    void nextTick(() => {
      details
        .querySelector<HTMLElement>('.menu-panel input, .menu-panel button, .menu-panel a')
        ?.focus()
    })
    return
  }
  if (details.contains(document.activeElement)) details.querySelector('summary')?.focus()
}

function onDocumentClick(event: MouseEvent) {
  const target = event.target
  if (!(target instanceof Node)) return
  if (switcher.value && !switcher.value.contains(target)) switcher.value.open = false
  if (quick.value && !quick.value.contains(target)) quick.value.open = false
  if (account.value && !account.value.contains(target)) account.value.open = false
  if (help.value && !help.value.contains(target)) help.value.open = false
  if (bell.value && !bell.value.contains(target)) bell.value.open = false
}

function onKey(event: KeyboardEvent) {
  if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey) return
  if (document.querySelector('[data-overlay]')) return
  const target = event.target
  if (
    target instanceof HTMLInputElement ||
    target instanceof HTMLTextAreaElement ||
    target instanceof HTMLSelectElement
  ) {
    return
  }
  event.preventDefault()
  lookupInput.value?.focus()
}

function countFor(kind: Item['count']) {
  if (kind === 'bugs') return openBugs.value?.total ?? 0
  if (kind === 'reviews') return pendingReviews.value?.total ?? 0
  return 0
}

watch(() => route.fullPath, closeMenus)
watch(project, (code) => {
  if (code) remember(code)
})
watch(projectMissing, (missing) => {
  const code = project.value
  if (!missing || !code) return
  const next = recent.value.filter((item) => item !== code)
  recent.value = next
  localStorage.setItem('guanka.recent', next.join(','))
})
onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onKey)
  if (project.value) remember(project.value)
})
onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onKey)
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
    lookup.value = ''
    await router.push(hit.path)
  } catch {
    lookupNote.value = t('nav.lookupMiss')
  }
}
</script>

<template>
  <div
    class="app-grid"
    :data-collapsed="collapsed ? 'true' : 'false'"
    :data-nav="navOpen ? 'open' : 'closed'"
  >
    <header class="app-toolbar">
      <button
        type="button"
        class="icon-button nav-mobile"
        :aria-label="t('nav.menuButton')"
        :aria-expanded="navOpen"
        @click="navOpen = !navOpen"
      >
        <LineIcon name="panel" :size="18" />
      </button>
      <button
        type="button"
        class="nav-size icon-button"
        :aria-label="collapsed ? t('nav.expand') : t('nav.collapse')"
        :title="collapsed ? t('nav.expand') : t('nav.collapse')"
        :aria-expanded="!collapsed"
        @click="toggleCollapsed"
      >
        <component :is="collapsed ? PanelLeftOpen : PanelLeftClose" :size="18" aria-hidden="true" />
      </button>
      <RouterLink class="brand" :to="workbenchLink">
        <BrandMark />
        <span class="hidden sm:inline">{{ brandName }}</span>
      </RouterLink>
      <details ref="switcher" class="menu min-w-0" @toggle="onMenuToggle">
        <!-- Chromium does not expose summary as a button, so the role is set explicitly. -->
        <summary class="menu-trigger w-full" role="button" data-testid="project-switch">
          <span class="min-w-0 truncate">{{ currentName }}</span>
          <LineIcon name="chevron" />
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
            <span class="text-xs text-muted">{{ item.code }}</span>
          </RouterLink>
          <p v-if="filtered.length === 0" class="px-2 py-3 text-sm text-muted">
            {{ t('nav.noProject') }}
          </p>
          <RouterLink class="menu-item menu-foot" to="/projects">{{
            t('nav.allProjects')
          }}</RouterLink>
        </div>
      </details>
      <form class="lookup min-w-0" @submit.prevent="jump">
        <Search :size="16" aria-hidden="true" />
        <input
          ref="lookupInput"
          v-model="lookup"
          data-testid="lookup"
          :placeholder="t('nav.lookupPlaceholder')"
          :aria-label="t('nav.lookup')"
          @input="lookupNote = ''"
        />
        <p v-if="lookupNote" class="lookup-note" role="status">{{ lookupNote }}</p>
      </form>
      <span class="flex-1" />
      <details v-if="entries.length" ref="quick" class="menu shrink-0" @toggle="onMenuToggle">
        <summary
          role="button"
          data-testid="new-item"
          :aria-label="t('nav.newItem')"
          :title="t('nav.newItem')"
          class="flex h-[34px] cursor-pointer list-none items-center gap-1 rounded-md bg-primary px-2 text-sm font-medium text-white hover:bg-primary-hover sm:px-3"
        >
          <Plus :size="17" aria-hidden="true" /><span class="hidden lg:inline">{{
            t('nav.newItem')
          }}</span>
        </summary>
        <div v-if="quickOpen" class="menu-panel right-0 w-44">
          <RouterLink
            v-for="item in entries"
            :key="item.kind"
            :data-kind="item.kind"
            class="menu-item justify-start gap-3"
            :to="entryTo(item.path, item.kind)"
            @click="closeMenus"
          >
            <component :is="item.icon" :size="16" :class="item.style" aria-hidden="true" /><span
              class="flex-1"
              >{{ item.title }}</span
            >
          </RouterLink>
        </div>
      </details>
      <button v-if="!props.me" type="button" class="text-sm text-muted" @click="toggleLocale">
        {{ t('app.switchLanguage') }}
      </button>
      <details
        v-if="props.me && !props.me.mustChangePassword"
        ref="bell"
        class="menu"
        @toggle="onMenuToggle"
      >
        <NotificationBell
          :key="props.me.id"
          :user="props.me.id"
          :open="bellOpen"
          @close="closeMenus"
        />
      </details>
      <details ref="help" class="menu" @toggle="onMenuToggle">
        <summary class="icon-button" role="button" :aria-label="t('nav.help')">
          <LineIcon name="help" :size="18" />
        </summary>
        <div class="menu-panel right-0 w-64 p-3 text-sm text-ink">{{ t('nav.helpBody') }}</div>
      </details>
      <details v-if="props.me" ref="account" class="menu" @toggle="onMenuToggle">
        <summary class="account-trigger" role="button">
          <span class="avatar" aria-hidden="true">{{ initial }}</span>
          <span class="max-sm:hidden">{{ props.me.name }}</span>
        </summary>
        <div class="menu-panel right-0 w-44">
          <RouterLink class="menu-item" to="/profile">{{ t('nav.profile') }}</RouterLink>
          <RouterLink class="menu-item" to="/profile#password">{{ t('nav.password') }}</RouterLink>
          <button type="button" class="menu-item w-full text-left" @click="toggleLocale">
            {{ t('nav.language') }} · {{ t('app.switchLanguage') }}
          </button>
          <button type="button" class="menu-item w-full text-left" @click="emit('logout')">
            {{ t('actions.logout') }}
          </button>
        </div>
      </details>
    </header>
    <aside class="app-side">
      <nav class="side-nav" :aria-label="t('nav.menu')">
        <div class="side-row">
          <RouterLink
            class="side-link"
            :class="{
              'side-link-on':
                route.name === 'my' || route.name === 'task' || route.name === 'tasks',
            }"
            :to="workbenchLink"
            :title="t('nav.my')"
            :aria-label="t('nav.my')"
          >
            <LineIcon name="workbench" :size="18" />
            <span v-if="!collapsed" class="min-w-0 flex-1 truncate">{{ t('nav.my') }}</span>
          </RouterLink>
        </div>
        <div class="side-row">
          <RouterLink
            class="side-link"
            :class="{ 'side-link-on': isOn('/projects', true) }"
            to="/projects"
            :title="t('nav.portfolio')"
            :aria-label="t('nav.portfolio')"
          >
            <LineIcon name="projects" :size="18" />
            <span v-if="!collapsed" class="min-w-0 flex-1 truncate">{{ t('nav.portfolio') }}</span>
          </RouterLink>
        </div>
        <template v-if="project && !projectMissing">
          <p v-if="!collapsed" class="side-label side-project" :title="currentName">
            {{ currentName }}
          </p>
          <template v-for="group in projectGroups" :key="group.id">
            <button
              v-if="group.label && !collapsed"
              type="button"
              class="side-label w-[calc(100%-1rem)] text-left"
              :aria-expanded="groupOpen(group.id)"
              @click="toggleGroup(group.id)"
            >
              {{ group.label }}<ChevronDown :size="14" aria-hidden="true" />
            </button>
            <template v-if="!group.label || collapsed || groupOpen(group.id)">
              <div v-for="link in group.items" :key="link.name" class="side-row">
                <RouterLink
                  class="side-link"
                  :class="{ 'side-link-on': isOn(link.to, link.exact) }"
                  :to="link.to"
                  :title="t(`nav.${link.name}`)"
                  :aria-label="t(`nav.${link.name}`)"
                >
                  <LineIcon :name="link.icon" :size="18" />
                  <span v-if="!collapsed" class="min-w-0 flex-1 truncate">{{
                    t(`nav.${link.name}`)
                  }}</span>
                </RouterLink>
                <RouterLink
                  v-if="link.count && !collapsed"
                  class="side-count"
                  :class="{ 'sr-only': countFor(link.count) === 0 }"
                  :to="
                    link.count === 'bugs'
                      ? {
                          path: `/projects/${project}/bugs`,
                          query: { assignee: 'me', status: 'active' },
                        }
                      : { path: `/projects/${project}/reviews`, query: { mine: '1' } }
                  "
                  :aria-label="
                    link.count === 'bugs'
                      ? t('bugs.openMine', { count: countFor('bugs') })
                      : t('reviews.pending', { count: countFor('reviews') })
                  "
                  :data-testid="link.count === 'bugs' ? 'open-bugs' : 'pending-reviews'"
                >
                  {{ countFor(link.count) }}
                </RouterLink>
              </div>
            </template>
          </template>
        </template>
        <template v-if="canViewOrg">
          <button
            v-if="!collapsed"
            type="button"
            class="side-label w-[calc(100%-1rem)] text-left"
            :aria-expanded="groupOpen('org')"
            @click="toggleGroup('org')"
          >
            {{ t('nav.org') }}<ChevronDown :size="14" aria-hidden="true" />
          </button>
          <template v-if="collapsed || groupOpen('org')">
            <div class="side-row">
              <RouterLink
                class="side-link"
                :class="{ 'side-link-on': isOn('/org/users') }"
                to="/org/users"
                :title="t('nav.users')"
                :aria-label="t('nav.users')"
              >
                <LineIcon name="users" :size="18" />
                <span v-if="!collapsed">{{ t('nav.users') }}</span>
              </RouterLink>
            </div>
            <div class="side-row">
              <RouterLink
                class="side-link"
                :class="{ 'side-link-on': isOn('/org/departments') }"
                to="/org/departments"
                :title="t('nav.departments')"
                :aria-label="t('nav.departments')"
              >
                <LineIcon name="departments" :size="18" />
                <span v-if="!collapsed">{{ t('nav.departments') }}</span>
              </RouterLink>
            </div>
            <div class="side-row">
              <RouterLink
                class="side-link"
                :class="{ 'side-link-on': isOn('/org/activity') }"
                to="/org/activity"
                :title="t('nav.company')"
                :aria-label="t('nav.company')"
              >
                <LineIcon name="company" :size="18" />
                <span v-if="!collapsed">{{ t('nav.company') }}</span>
              </RouterLink>
            </div>
          </template>
        </template>
        <template v-if="canViewAdmin">
          <button
            v-if="!collapsed"
            type="button"
            class="side-label w-[calc(100%-1rem)] text-left"
            :aria-expanded="groupOpen('admin')"
            @click="toggleGroup('admin')"
          >
            {{ t('nav.admin') }}<ChevronDown :size="14" aria-hidden="true" />
          </button>
          <template v-if="collapsed || groupOpen('admin')">
            <div class="side-row">
              <RouterLink
                class="side-link"
                :class="{ 'side-link-on': isOn('/admin/settings') }"
                to="/admin/settings"
                :title="t('nav.adminSettings')"
                :aria-label="t('nav.adminSettings')"
              >
                <LineIcon name="settings" :size="18" />
                <span v-if="!collapsed">{{ t('nav.adminSettings') }}</span>
              </RouterLink>
            </div>
            <div class="side-row">
              <RouterLink
                class="side-link"
                :class="{ 'side-link-on': isOn('/admin/system') }"
                to="/admin/system"
                :title="t('nav.adminSystem')"
                :aria-label="t('nav.adminSystem')"
              >
                <LineIcon name="server" :size="18" />
                <span v-if="!collapsed">{{ t('nav.adminSystem') }}</span>
              </RouterLink>
            </div>
          </template>
        </template>
      </nav>
    </aside>
    <main class="app-main">
      <p class="sr-only" data-testid="shell-path" aria-hidden="true">{{ route.fullPath }}</p>
      <EmptyState v-if="projectMissing && route.name !== 'my'" data-testid="project-missing">
        <p class="text-base font-medium">{{ t('nav.projectMissing') }}</p>
        <RouterLink class="go-person" to="/projects">{{ t('nav.backToProjects') }}</RouterLink>
      </EmptyState>
      <template v-else>
        <p
          v-if="readonlyText"
          class="project-notice mb-4 rounded-md border border-line bg-canvas px-3 py-2 text-sm"
          data-testid="project-readonly"
        >
          {{ readonlyText }}
        </p>
        <slot />
      </template>
    </main>
  </div>
</template>
