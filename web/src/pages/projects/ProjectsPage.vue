<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import type { components } from '@/api/schema'
import AsyncState from '@/components/AsyncState.vue'
import CountText from '@/components/CountText.vue'
import EmptyState from '@/components/EmptyState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import ProjectProfileForm, { type ProjectProfile } from '@/components/ProjectProfileForm.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Checkbox from '@/components/ui/checkbox.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { activeSort, ariaSort, nextSort, pagerState } from '@/lib/list-query'
import { errorText, fieldMessage } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type Project = components['schemas']['Project']
type PortfolioRow = components['schemas']['PortfolioRow']

const pageSize = 20
const { t, te, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const client = useQueryClient()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function stringQuery(key: string) {
  const value = route.query[key]
  return typeof value === 'string' ? value : ''
}

const view = computed(() => (route.query.view === 'overview' ? 'overview' : 'mine'))
const layout = computed(() => (route.query.layout === 'table' ? 'table' : 'cards'))
const statusFilter = computed(() => stringQuery('status'))
const offset = computed(() => Number(stringQuery('offset')) || 0)
const retiredSorts = new Set(['owner', 'department'])

const portfolioKey = computed(() => {
  const sort = stringQuery('sort')
  const retired = retiredSorts.has(sort)
  return {
    status: stringQuery('status'),
    departmentId: stringQuery('departmentId'),
    ownerId: stringQuery('ownerId'),
    health: stringQuery('health'),
    q: stringQuery('q'),
    sort: retired ? '' : sort,
    order: retired ? '' : stringQuery('order'),
    offset: offset.value,
  }
})

const projects = useQuery({
  queryKey: computed(() => ['projects', statusFilter.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects', {
        params: { query: statusFilter.value ? { status: statusFilter.value } : {} },
      }),
    ),
})
const portfolio = useQuery({
  queryKey: computed(() => ['portfolio', portfolioKey.value]),
  enabled: computed(() => view.value === 'overview'),
  queryFn: () => call(api.GET('/api/portfolio', { params: { query: portfolioParams() } })),
})
const templates = useQuery({
  queryKey: ['templates'],
  queryFn: () => call(api.GET('/api/templates')),
})
const departments = useQuery({
  queryKey: ['departments'],
  queryFn: async () => {
    try {
      return await call(api.GET('/api/departments'))
    } catch {
      return { items: [] }
    }
  },
})
const users = useQuery({
  queryKey: ['users', 'portfolio'],
  enabled: computed(() => view.value === 'overview'),
  queryFn: async () => {
    try {
      return await call(api.GET('/api/users', { params: { query: { limit: '200', offset: '0' } } }))
    } catch {
      return { items: [], total: 0 }
    }
  },
})
const meQuery = useQuery({
  queryKey: ['me'],
  queryFn: () => call(api.GET('/api/auth/me')),
})

const allowed = computed(() => projects.data.value?.allowedActions ?? [])
const canCreate = computed(() => allowed.value.includes('create'))
const canOverview = computed(() => allowed.value.includes('overview'))
const views = computed(() => {
  const items = [{ id: 'mine', label: t('nav.participating') }]
  if (canOverview.value) items.push({ id: 'overview', label: t('nav.overview') })
  return items
})
const pending = computed(() =>
  view.value === 'overview' ? portfolio.isPending.value : projects.isPending.value,
)
const loadError = computed(() =>
  view.value === 'overview' ? portfolio.error.value : projects.error.value,
)
const total = computed(() =>
  view.value === 'overview' ? portfolio.data.value?.total : projects.data.value?.total,
)
const pager = computed(() => pagerState(offset.value, portfolio.data.value?.total, pageSize))
const departmentItems = computed(() => departments.data.value?.items ?? [])
const templateOptions = computed(() => {
  const items = templates.data.value?.items ?? []
  if (items.length === 0) return [{ id: 'zh-CN', name: String(t('projects.templateZh')) }]
  return items.map((item) => ({
    id: item.id,
    name: item.id === 'zh-CN' ? String(t('projects.templateZh')) : item.name,
  }))
})
const userItems = computed(() => users.data.value?.items ?? [])
const createOwners = computed(() => {
  const self = meQuery.data.value
  const people = (createUsers.data.value?.items ?? []).filter((item) => item.status === 'active')
  const options = people.map((item) => ({ id: item.id, name: item.name }))
  if (self && !options.some((item) => item.id === self.id)) {
    options.unshift({ id: self.id, name: self.name })
  }
  return options
})
const editProfile = computed<ProjectProfile>(() => ({
  code: code.value,
  name: name.value,
  status: status.value || 'active',
  departmentId: departmentId.value,
  ownerId: ownerId.value,
  ownerName: ownerName.value,
  startsOn: startsOn.value,
  endsOn: endsOn.value,
  summary: summary.value,
}))
const editOwners = computed(() => {
  const options = (editMembers.data.value?.items ?? [])
    .filter(
      (item) =>
        item.kind === 'human' && item.role === 'manager' && item.status === 'active' && item.userId,
    )
    .map((item) => ({ id: item.userId ?? '', name: item.name }))
  if (ownerId.value && !options.some((item) => item.id === ownerId.value)) {
    options.unshift({ id: ownerId.value, name: ownerName.value || ownerId.value })
  }
  return options
})

const creating = ref(false)
const editingCode = ref('')
const createUsers = useQuery({
  queryKey: ['users', 'create-owner'],
  enabled: computed(() => creating.value),
  queryFn: async () => {
    try {
      return await call(
        api.GET('/api/users', {
          params: { query: { limit: '200', offset: '0', status: 'active' } },
        }),
      )
    } catch {
      return { items: [], total: 0 }
    }
  },
})
const editMembers = useQuery({
  queryKey: computed(() => ['projects', editingCode.value, 'members']),
  enabled: computed(() => editingCode.value !== ''),
  queryFn: async () => {
    try {
      return await call(
        api.GET('/api/projects/{project}/members', {
          params: { path: { project: editingCode.value } },
        }),
      )
    } catch {
      return { items: [], total: 0 }
    }
  },
})
const code = ref('')
const name = ref('')
const departmentId = ref('')
const ownerId = ref('')
const ownerName = ref('')
const startsOn = ref('')
const endsOn = ref('')
const summary = ref('')
const status = ref('active')
const templateId = ref('zh-CN')
const onboarding = ref(false)
const error = ref<unknown>(null)
const saving = ref(false)
const projectCodePattern = /^[a-z][a-z0-9-]{1,31}$/
const codeInvalid = computed(() => {
  const value = code.value.trim()
  return value !== '' && !projectCodePattern.test(value)
})
const codeFormatError = computed(() => {
  const err = error.value
  return (
    err instanceof ApiError &&
    err.code === 'VALIDATION_FAILED' &&
    err.details.some((item) => item.location === 'body.code')
  )
})
const codeHintBad = computed(() => codeInvalid.value || codeFormatError.value)
const canSubmitProject = computed(
  () => projectCodePattern.test(code.value.trim()) && name.value.trim() !== '',
)

watch(canOverview, (ok) => {
  if (projects.data.value && view.value === 'overview' && !ok) {
    const query = { ...route.query }
    delete query.view
    void router.replace({ query })
  }
})

function portfolioParams() {
  const key = portfolioKey.value
  return {
    ...(key.status ? { status: key.status } : {}),
    ...(key.departmentId ? { departmentId: key.departmentId } : {}),
    ...(key.ownerId ? { ownerId: key.ownerId } : {}),
    ...(key.health ? { health: key.health } : {}),
    ...(key.q ? { q: key.q } : {}),
    ...(key.sort ? { sort: key.sort } : {}),
    ...(key.order ? { order: key.order } : {}),
    ...(key.offset ? { offset: String(key.offset) } : {}),
    limit: String(pageSize),
  }
}

function setView(next: string) {
  const query = { ...route.query }
  if (next === 'overview') query.view = 'overview'
  else delete query.view
  void router.replace({ query })
}

function setLayout(next: 'cards' | 'table') {
  const query = { ...route.query }
  if (next === 'table') query.layout = 'table'
  else delete query.layout
  void router.replace({ query })
}

function setFilter(key: string, value: string) {
  const query = { ...route.query }
  if (value) query[key] = value
  else delete query[key]
  delete query.offset
  void router.replace({ query })
}

const filtersOn = computed(
  () =>
    Boolean(stringQuery('status')) ||
    Boolean(stringQuery('departmentId')) ||
    Boolean(stringQuery('ownerId')) ||
    Boolean(stringQuery('health')) ||
    Boolean(stringQuery('q')),
)

function clearFilters() {
  const query = { ...route.query }
  for (const key of ['status', 'departmentId', 'ownerId', 'health', 'q', 'offset']) {
    delete query[key]
  }
  void router.replace({ query })
}

function currentSort() {
  return activeSort(portfolioKey.value.sort, portfolioKey.value.order, 'name', 'asc')
}

function headerSort(key: string) {
  const current = currentSort()
  return ariaSort(current.sort, current.order, key)
}

function sortBy(key: string) {
  const current = currentSort()
  const next = nextSort(current.sort, current.order, key)
  const query = { ...route.query }
  query.sort = next.sort
  query.order = next.order
  delete query.offset
  void router.replace({ query })
}

function applyMetric(which: 'active' | 'red' | 'pending' | 'severe') {
  const query = { ...route.query }
  query.view = 'overview'
  delete query.offset
  if (which === 'active') {
    query.status = 'active'
    delete query.health
  } else if (which === 'red') {
    query.health = 'red'
  } else if (which === 'pending') {
    query.sort = 'pending'
    query.order = 'desc'
  } else {
    query.sort = 'severe'
    query.order = 'desc'
  }
  void router.replace({ query })
}

function setOffset(next: number) {
  const query = { ...route.query }
  if (next > 0) query.offset = String(next)
  else delete query.offset
  void router.replace({ query })
}

function refetch() {
  if (view.value === 'overview') void portfolio.refetch()
  else void projects.refetch()
}

function resetForm() {
  code.value = ''
  name.value = ''
  departmentId.value = ''
  ownerId.value = meQuery.data.value?.id ?? ''
  ownerName.value = meQuery.data.value?.name ?? ''
  startsOn.value = ''
  endsOn.value = ''
  summary.value = ''
  templateId.value = 'zh-CN'
  onboarding.value = false
  status.value = 'active'
  error.value = null
}

function openCreate() {
  editingCode.value = ''
  resetForm()
  creating.value = true
}

function openEdit(item: Project) {
  creating.value = false
  code.value = item.code
  name.value = item.name
  departmentId.value = item.departmentId ?? ''
  ownerId.value = item.ownerId ?? ''
  ownerName.value = item.ownerName ?? ''
  startsOn.value = (item.startsOn ?? '').slice(0, 10)
  endsOn.value = (item.endsOn ?? '').slice(0, 10)
  summary.value = item.summary ?? ''
  status.value = item.status || 'active'
  error.value = null
  editingCode.value = item.code
}

function closeSheets() {
  creating.value = false
  editingCode.value = ''
}

watch(
  [() => route.query.create, () => projects.isFetched.value],
  () => {
    if (route.query.create !== '1' || !projects.isFetched.value) return
    if (canCreate.value) openCreate()
    const query = { ...route.query }
    delete query.create
    void router.replace({ query })
  },
  { immediate: true },
)

function profileBody(draft: ProjectProfile) {
  return {
    name: draft.name.trim(),
    summary: draft.summary,
    departmentId: draft.departmentId,
    startsOn: draft.startsOn,
    endsOn: draft.endsOn,
    status: draft.status,
    ...(draft.ownerId ? { ownerId: draft.ownerId } : {}),
  }
}

async function saveEdit(draft: ProjectProfile) {
  if (!editingCode.value) return
  error.value = null
  saving.value = true
  try {
    await call(
      api.PATCH('/api/projects/{project}', {
        params: { path: { project: editingCode.value } },
        body: profileBody(draft),
      }),
    )
    closeSheets()
    succeeded(translate('actions.saved'))
    await client.invalidateQueries({ queryKey: ['projects'] })
    await client.invalidateQueries({ queryKey: ['portfolio'] })
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function save() {
  if (!canSubmitProject.value) return
  error.value = null
  saving.value = true
  const made = code.value.trim()
  const onboard = onboarding.value
  try {
    await call(
      api.POST('/api/projects', {
        body: {
          code: made,
          name: name.value.trim(),
          ...(summary.value.trim() ? { summary: summary.value.trim() } : {}),
          ...(departmentId.value ? { departmentId: departmentId.value } : {}),
          ...(ownerId.value ? { ownerId: ownerId.value } : {}),
          ...(startsOn.value ? { startsOn: startsOn.value } : {}),
          ...(endsOn.value ? { endsOn: endsOn.value } : {}),
          template: templateId.value || 'zh-CN',
          onboarding: onboard,
        },
      }),
    )
    closeSheets()
    succeeded(translate('projects.created'))
    await client.invalidateQueries({ queryKey: ['projects'] })
    await client.invalidateQueries({ queryKey: ['portfolio'] })
    await router.push(onboard ? `/projects/${made}/onboarding` : `/projects/${made}`)
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

function healthDot(health: string | undefined) {
  if (health === 'red') return 'bg-danger'
  if (health === 'yellow') return 'bg-warning'
  if (health === 'green') return 'bg-success'
  return ''
}

function healthText(health: string | undefined) {
  const key = `projects.health_${health}`
  return health && te(key) ? t(key) : t('states.none')
}

function reasonText(list: string[] | undefined) {
  const sep = locale.value === 'en' ? ', ' : '、'
  return (list ?? [])
    .map((code) => {
      const key = `projects.reason_${code}`
      return te(key) ? String(t(key)) : code
    })
    .join(sep)
}

function projectStatus(value: string | undefined) {
  const key = `projects.status_${value}`
  return value && te(key) ? t(key) : value || t('states.none')
}

function personLine(row: PortfolioRow) {
  const owner = row.ownerName?.trim() ?? ''
  const department = row.departmentName?.trim() ?? ''
  if (owner && department) return `${owner} · ${department}`
  return owner || department
}

function phaseLines(row: PortfolioRow) {
  const phase = row.currentPhase ? String(t(`phase.${row.currentPhase}`)) : ''
  const statusKey = `status.${row.phaseStatus}`
  const status = row.phaseStatus && te(statusKey) ? String(t(statusKey)) : ''
  if (!phase && !status) return { phase: String(t('states.none')), status: '' }
  return { phase: phase || String(t('states.none')), status }
}

function whenText(value: string | undefined) {
  return showWhen(value, new Date(), t('time.yesterday')) || t('states.none')
}
</script>

<template>
  <ListPage
    :title="t('projects.title')"
    :total="total"
    :views="views"
    :view="view"
    @update:view="setView"
  >
    <template #actions>
      <template v-if="view === 'mine'">
        <Button
          class="pressable"
          variant="ghost"
          :aria-pressed="layout === 'cards'"
          @click="setLayout('cards')"
        >
          {{ t('nav.cards') }}
        </Button>
        <Button
          class="pressable"
          variant="ghost"
          :aria-pressed="layout === 'table'"
          @click="setLayout('table')"
        >
          {{ t('nav.table') }}
        </Button>
      </template>
      <Button v-if="canCreate" @click="openCreate">{{ t('projects.create') }}</Button>
    </template>
    <template #filters>
      <FilterBar :clearable="filtersOn" @clear="clearFilters">
        <Select
          :model-value="stringQuery('status')"
          :aria-label="t('projects.filterStatus')"
          @update:model-value="setFilter('status', $event)"
        >
          <option value="">{{ t('projects.allStatus') }}</option>
          <option value="active">{{ t('projects.status_active') }}</option>
          <option value="paused">{{ t('projects.status_paused') }}</option>
          <option value="closed">{{ t('projects.status_closed') }}</option>
        </Select>
        <template v-if="view === 'overview'">
          <Select
            :model-value="stringQuery('departmentId')"
            :aria-label="t('projects.filterDepartment')"
            @update:model-value="setFilter('departmentId', $event)"
          >
            <option value="">{{ t('projects.allDepartment') }}</option>
            <option v-for="item in departmentItems" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </Select>
          <Select
            :model-value="stringQuery('ownerId')"
            :aria-label="t('projects.filterOwner')"
            @update:model-value="setFilter('ownerId', $event)"
          >
            <option value="">{{ t('projects.allOwner') }}</option>
            <option v-for="item in userItems" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </Select>
          <Select
            :model-value="stringQuery('health')"
            :aria-label="t('projects.filterHealth')"
            @update:model-value="setFilter('health', $event)"
          >
            <option value="">{{ t('projects.allHealth') }}</option>
            <option value="red">{{ t('projects.health_red') }}</option>
            <option value="yellow">{{ t('projects.health_yellow') }}</option>
            <option value="green">{{ t('projects.health_green') }}</option>
            <option value="none">{{ t('projects.health_none') }}</option>
          </Select>
          <SearchField
            id="portfolio-q"
            :model-value="stringQuery('q')"
            :label="t('projects.filterQuery')"
            @search="setFilter('q', $event)"
          />
        </template>
      </FilterBar>
    </template>
    <AsyncState :pending="pending" :error="loadError" @retry="refetch()">
      <div v-if="view === 'overview'" class="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <button type="button" class="metric" @click="applyMetric('active')">
          <span class="metric-label">{{ t('projects.metricActive') }}</span>
          <span class="metric-value"
            ><CountText :value="portfolio.data.value?.activeProjects ?? 0"
          /></span>
        </button>
        <button type="button" class="metric" @click="applyMetric('red')">
          <span class="metric-label">{{ t('projects.metricRed') }}</span>
          <span class="metric-value"
            ><CountText :value="portfolio.data.value?.redProjects ?? 0"
          /></span>
        </button>
        <button type="button" class="metric" @click="applyMetric('pending')">
          <span class="metric-label">{{ t('projects.metricPending') }}</span>
          <span class="metric-value"
            ><CountText :value="portfolio.data.value?.pendingReviews ?? 0"
          /></span>
        </button>
        <button type="button" class="metric" @click="applyMetric('severe')">
          <span class="metric-label">{{ t('projects.metricSevere') }}</span>
          <span class="metric-value"
            ><CountText :value="portfolio.data.value?.severeBugs ?? 0"
          /></span>
        </button>
      </div>
      <EmptyState
        v-if="
          (view === 'overview'
            ? (portfolio.data.value?.items.length ?? 0)
            : (projects.data.value?.items.length ?? 0)) === 0
        "
      >
        <p>{{ view === 'overview' ? t('projects.overviewEmpty') : t('projects.empty') }}</p>
        <p v-if="!stringQuery('status') && !stringQuery('health') && !stringQuery('q')">
          {{ canCreate ? t('projects.emptyAdmin') : t('projects.emptyUser') }}
        </p>
        <Button v-if="canCreate" @click="openCreate">{{ t('projects.create') }}</Button>
      </EmptyState>
      <div
        v-else-if="view === 'overview'"
        class="overflow-x-auto rounded-lg border border-line bg-white"
      >
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('health')"
                @sort="sortBy('health')"
              >
                {{ t('projects.health') }}
              </SortHeader>
              <SortHeader
                data-primary
                class="primary head-wrap"
                :order="headerSort('name')"
                @sort="sortBy('name')"
              >
                {{ t('projects.name') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('status')"
                @sort="sortBy('status')"
              >
                {{ t('projects.status') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('version')"
                @sort="sortBy('version')"
              >
                {{ t('projects.version') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('phase')"
                @sort="sortBy('phase')"
              >
                {{ t('projects.phase') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('progress')"
                @sort="sortBy('progress')"
              >
                {{ t('projects.progress') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('blockers')"
                @sort="sortBy('blockers')"
              >
                {{ t('projects.blockers') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('pending')"
                @sort="sortBy('pending')"
              >
                {{ t('projects.pending') }}
              </SortHeader>
              <SortHeader class="fit" :order="headerSort('severe')" @sort="sortBy('severe')">
                {{ t('projects.severe') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('overdue')"
                @sort="sortBy('overdue')"
              >
                {{ t('projects.overdue') }}
              </SortHeader>
              <SortHeader
                class="fit head-wrap"
                :order="headerSort('activity')"
                @sort="sortBy('activity')"
              >
                {{ t('projects.activity') }}
              </SortHeader>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in portfolio.data.value?.items ?? []" :key="item.code" class="border-b">
              <td class="fit p-2" :title="reasonText(item.healthReasons)">
                <span class="inline-flex items-center gap-2">
                  <span
                    v-if="healthDot(item.health)"
                    class="inline-block h-2.5 w-2.5 rounded-full"
                    :class="healthDot(item.health)"
                  />
                  {{ healthText(item.health) }}
                </span>
              </td>
              <td class="primary p-2">
                <RouterLink class="cell-clip" :title="item.name" :to="`/projects/${item.code}`">{{
                  item.name
                }}</RouterLink>
                <span v-if="personLine(item)" class="subline" :title="personLine(item)">{{
                  personLine(item)
                }}</span>
              </td>
              <td class="fit p-2">{{ projectStatus(item.status) }}</td>
              <td class="fit p-2">{{ item.currentVersion || t('states.none') }}</td>
              <td class="fit p-2">
                <span class="block whitespace-nowrap">{{ phaseLines(item).phase }}</span>
                <span v-if="phaseLines(item).status" class="block whitespace-nowrap">{{
                  phaseLines(item).status
                }}</span>
              </td>
              <td class="fit p-2">{{ item.requirementPassed }}/{{ item.requirementTotal }}</td>
              <td class="fit p-2">{{ item.blockers }}</td>
              <td class="fit p-2">{{ item.pendingReviews }}</td>
              <td class="fit p-2">{{ item.severeBugs }}</td>
              <td class="fit p-2">{{ item.overdueTasks }}</td>
              <td class="fit p-2">{{ whenText(item.lastActivity) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div
        v-else-if="layout === 'table'"
        class="overflow-x-auto rounded-lg border border-line bg-white"
      >
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th data-primary class="primary p-2">{{ t('projects.name') }}</th>
              <th class="fit p-2">{{ t('projects.code') }}</th>
              <th class="fit p-2">{{ t('projects.owner') }}</th>
              <th class="fit head-wrap p-2">{{ t('projects.version') }}</th>
              <th class="fit head-wrap p-2">{{ t('projects.phase') }}</th>
              <th class="fit p-2">{{ t('projects.health') }}</th>
              <th class="fit p-2">{{ t('projects.todos') }}</th>
              <th class="fit p-2">{{ t('projects.role') }}</th>
              <th class="fit p-2" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in projects.data.value?.items ?? []" :key="item.id" class="border-b">
              <td class="primary p-2">
                <RouterLink class="cell-clip" :title="item.name" :to="`/projects/${item.code}`">{{
                  item.name
                }}</RouterLink>
              </td>
              <td class="fit p-2">{{ item.code }}</td>
              <td class="fit p-2">{{ item.ownerName || t('states.none') }}</td>
              <td class="fit p-2">{{ item.currentVersion || t('states.none') }}</td>
              <td class="fit p-2">
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
              </td>
              <td class="fit p-2" :title="reasonText(item.healthReasons)">
                {{ healthText(item.health) }}
              </td>
              <td class="fit p-2">{{ item.myTodoCount ?? 0 }}</td>
              <td class="fit p-2">
                {{ item.myRole ? t(`role.${item.myRole}`) : t('states.none') }}
              </td>
              <td class="fit p-2">
                <Button
                  v-if="item.allowedActions?.includes('edit')"
                  variant="ghost"
                  @click="openEdit(item)"
                >
                  {{ t('projects.edit') }}
                </Button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ul v-else class="grid gap-3 sm:grid-cols-2">
        <li v-for="item in projects.data.value?.items ?? []" :key="item.id">
          <RouterLink class="metric project-card h-full" :to="`/projects/${item.code}`">
            <span class="flex items-start justify-between gap-2">
              <span class="flex items-center gap-2">
                <span class="line-clamp-2 font-medium text-ink" :title="item.name">{{
                  item.name
                }}</span>
                <span
                  v-if="item.status === 'paused' || item.status === 'closed'"
                  class="text-sm font-normal text-muted"
                  data-testid="project-status"
                  >{{ t(`projects.status_${item.status}`) }}</span
                >
              </span>
              <Button
                v-if="item.allowedActions?.includes('edit')"
                variant="ghost"
                @click.prevent.stop="openEdit(item)"
              >
                {{ t('projects.edit') }}
              </Button>
            </span>
            <span class="mt-1 block text-sm text-muted">{{ item.code }}</span>
            <span class="mt-3 block text-sm">
              <span class="text-muted">{{ t('projects.owner') }}</span>
              <span class="text-ink" data-testid="project-card-owner">{{
                ` ${item.ownerName || t('states.none')}`
              }}</span>
            </span>
            <span class="block text-sm">
              <span class="text-muted">{{ t('projects.version') }}</span>
              <span class="text-ink">{{ ` ${item.currentVersion || t('states.none')}` }}</span>
            </span>
            <span class="block text-sm">
              <span class="text-muted">{{ t('projects.phase') }}</span>
              <span class="text-ink">{{
                ' ' + (item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none'))
              }}</span>
            </span>
            <span
              class="mt-1 flex items-center gap-2 text-sm"
              :title="reasonText(item.healthReasons)"
            >
              <span
                v-if="healthDot(item.health)"
                class="inline-block h-2.5 w-2.5 rounded-full"
                :class="healthDot(item.health)"
              />
              <span class="text-muted">{{ t('projects.health') }}</span>
              <span class="text-ink">{{ ` ${healthText(item.health)}` }}</span>
            </span>
            <span class="block text-sm">
              <span class="text-muted">{{ t('projects.todos') }}</span>
              <span class="text-ink">{{ ` ${item.myTodoCount ?? 0}` }}</span>
            </span>
            <span v-if="item.myRole" class="block text-sm">
              <span class="text-muted">{{ t('projects.role') }}</span>
              <span class="text-ink">{{ ' ' + t(`role.${item.myRole}`) }}</span>
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
    <template v-if="view === 'overview' && pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="portfolio.data.value?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
    <Sheet
      :open="creating || editingCode !== ''"
      :title="editingCode ? t('projects.edit') : t('projects.create')"
      @close="closeSheets"
    >
      <ProjectProfileForm
        v-if="editingCode"
        :profile="editProfile"
        :departments="departmentItems"
        :owners="editOwners"
        :editable="true"
        :error="error"
        :saving="saving"
        @save="saveEdit"
      />
      <form v-else id="project-form" class="grid gap-3" @submit.prevent="save">
        <div>
          <Label for="project-code">{{ t('projects.code') }}</Label>
          <Input
            id="project-code"
            v-model="code"
            class="mt-1"
            required
            aria-describedby="project-code-hint"
            :aria-invalid="
              codeHintBad || fieldMessage(translate, error, 'body.code') ? 'true' : undefined
            "
          />
          <p
            id="project-code-hint"
            data-testid="project-code-hint"
            class="mt-1 text-sm"
            :class="codeHintBad ? 'text-danger' : 'text-muted'"
          >
            {{ t('projects.codeHint') }}
          </p>
          <p v-if="!codeFormatError" class="text-sm text-danger">
            {{ fieldMessage(translate, error, 'body.code') }}
          </p>
        </div>
        <div>
          <Label for="project-name">{{ t('projects.name') }}</Label>
          <Input
            id="project-name"
            v-model="name"
            class="mt-1"
            required
            :aria-invalid="fieldMessage(translate, error, 'body.name') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.name') }}</p>
        </div>
        <div>
          <Label for="project-owner">{{ t('projects.owner') }}</Label>
          <Select
            id="project-owner"
            v-model="ownerId"
            class="mt-1"
            :aria-invalid="fieldMessage(translate, error, 'body.ownerId') ? 'true' : undefined"
          >
            <option v-for="item in createOwners" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </Select>
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.ownerId') }}</p>
        </div>
        <div>
          <Label for="project-template">{{ t('projects.template') }}</Label>
          <Select id="project-template" v-model="templateId" class="mt-1">
            <option v-for="item in templateOptions" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </Select>
          <p class="mt-1 text-sm text-muted">{{ t('projects.templateHint') }}</p>
        </div>
        <label class="flex items-center gap-2 text-sm" for="project-onboarding">
          <Checkbox
            id="project-onboarding"
            :checked="onboarding"
            @change="onboarding = ($event.target as HTMLInputElement).checked"
          />
          {{ t('projects.onboarding') }}
        </label>
        <div>
          <Label for="project-department">{{ t('projects.department') }}</Label>
          <Select id="project-department" v-model="departmentId" class="mt-1">
            <option value="">{{ t('states.notSet') }}</option>
            <option v-for="item in departmentItems" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </Select>
        </div>
        <div>
          <Label for="project-start">{{ t('projects.startsOn') }}</Label>
          <Input
            id="project-start"
            v-model="startsOn"
            type="date"
            class="mt-1"
            :aria-invalid="fieldMessage(translate, error, 'body.startsOn') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.startsOn') }}</p>
        </div>
        <div>
          <Label for="project-end">{{ t('projects.endsOn') }}</Label>
          <Input
            id="project-end"
            v-model="endsOn"
            type="date"
            class="mt-1"
            :aria-invalid="fieldMessage(translate, error, 'body.endsOn') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.endsOn') }}</p>
        </div>
        <div>
          <Label for="project-summary">{{ t('projects.summary') }}</Label>
          <Textarea id="project-summary" v-model="summary" class="mt-1" rows="3" />
        </div>
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="closeSheets">{{
          t('actions.cancel')
        }}</Button>
        <Button
          type="submit"
          form="project-form"
          data-testid="project-submit"
          :disabled="saving || (!editingCode && !canSubmitProject)"
        >
          {{ editingCode ? t('actions.save') : t('projects.create') }}
        </Button>
      </template>
    </Sheet>
  </ListPage>
</template>
