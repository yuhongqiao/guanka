<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  Bug,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  ClipboardCheck,
  FileText,
  FolderKanban,
  ListChecks,
  OctagonAlert,
  RefreshCw,
  TestTube2,
} from '@lucide/vue'
import CountText from '@/components/CountText.vue'
import { vTabRail } from '@/lib/motion'
import type { components } from '@/api/schema'
import SearchField from '@/components/SearchField.vue'
import ListPager from '@/components/ListPager.vue'
import Select from '@/components/ui/select.vue'
import { useListAddress } from '@/lib/work-list'
import EmptyState from '@/components/EmptyState.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { activityPhrase, type ActivityNote } from '@/lib/activity'
import { showDate, showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const WorkPanel = defineAsyncComponent(() => import('./WorkPanel.vue'))
type WorkRow = components['schemas']['WorkItem']
const tabs = ['todos', 'done', 'created', 'agentTasks', 'claimable'] as const
const buckets = {
  handoffs: 'handoff',
  bugs: 'bug',
  tasks: 'task',
  reviews: 'review',
  cases: 'case',
  blockers: 'blocker',
} as const
type Bucket = keyof typeof buckets
const categories = Object.keys(buckets) as Bucket[]

const { t, te, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const claimError = ref<unknown>(null)
const busy = ref('')
const selected = ref('')
const overview = ref(false)
const drafts = ref<Record<string, string>>({})
const result = ref('')
const list = ref<HTMLElement>()
const symbols: Record<string, typeof Bug> = {
  bug: Bug,
  handoff: FileText,
  task: ListChecks,
  review: ClipboardCheck,
  case: TestTube2,
  blocker: OctagonAlert,
}
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const { filters, offset, pageSize, setQuery, setOffset } = useListAddress([
  'project',
  'category',
  'q',
  'sprint',
  'kind',
])
const tab = computed(() => tabs.find((k) => k === filters.value.kind) ?? 'todos')
const history = computed(() => tab.value === 'done' || tab.value === 'created')
const types = computed(() =>
  categories.filter((c) => {
    if (tab.value === 'claimable') return false
    if (tab.value === 'agentTasks') return c === 'tasks' || c === 'bugs'
    return !history.value || ['tasks', 'bugs', 'handoffs'].includes(c)
  }),
)
// Keep links to the previous individual queues working.
const category = computed(() => {
  const k = types.value.find(
    (c) => filters.value.kind === c || filters.value.category === buckets[c],
  )
  return k ? buckets[k] : ''
})
const taskOnly = computed(() => tab.value === 'todos' && category.value === 'task')
const sprint = computed(() => taskOnly.value && filters.value.sprint === 'current')
const filtered = computed(() => !!(filters.value.q || category.value || sprint.value))
// Viewing all queues does not change the project used by navigation and quick entry.
const queueProject = computed(() =>
  route.query.scope === 'all' ? undefined : filters.value.project,
)
const canReturn = computed(() => {
  const back = router.options.history.state.back
  return (
    !!filters.value.project &&
    typeof back === 'string' &&
    back.startsWith('/projects/') &&
    router.resolve(back).params.project === filters.value.project
  )
})
const params = computed(() => ({
  kind: tab.value,
  project: queueProject.value,
  category: category.value || undefined,
  q: filters.value.q,
  sprint: sprint.value ? 'current' : undefined,
  limit: pageSize.value,
  offset: offset.value,
}))
const desk = useQuery({
  queryKey: computed(() => ['my', params.value]),
  queryFn: ({ signal }) => call(api.GET('/api/my', { params: { query: params.value }, signal })),
  refetchOnWindowFocus: 'always',
})
const counts = computed(() => desk.data.value?.counts)
const groups = computed(() => desk.data.value?.groups ?? [])
const empty = computed(() => {
  if (filtered.value) return 'my.noResult'
  return {
    todos: 'my.empty',
    done: 'my.emptyDone',
    created: 'my.emptyCreated',
    agentTasks: 'my.emptyAI',
    claimable: 'my.emptyClaim',
  }[tab.value]
})
function selectTab(next: (typeof tabs)[number]) {
  setQuery({ kind: next === 'todos' ? undefined : next, category: undefined, sprint: undefined })
}
function selectType(next?: Bucket) {
  setQuery({
    kind: tab.value === 'todos' ? undefined : tab.value,
    category: next ? buckets[next] : undefined,
    sprint: undefined,
  })
}
function clear() {
  setQuery({
    kind: tab.value === 'todos' ? undefined : tab.value,
    q: undefined,
    category: undefined,
    sprint: undefined,
  })
}
function keyOf(item: WorkRow) {
  return [item.project, item.kind, item.id, item.ref].join(':')
}
function previewable(item: WorkRow) {
  return (tab.value === 'todos' || history.value) && ['handoff', 'bug', 'task'].includes(item.kind)
}
const queue = computed(() => groups.value.flatMap((g) => g.items.filter(previewable)))
const position = computed(() => queue.value.findIndex((row) => keyOf(row) === selected.value))
const current = computed(() => queue.value[position.value])
function choose(row: WorkRow | undefined) {
  if (!row) return
  overview.value = false
  result.value = ''
  selected.value = keyOf(row)
}
function reveal() {
  list.value
    ?.querySelector('.chosen:not(.queue-leave-active)')
    ?.scrollIntoView?.({ block: 'nearest' })
}
watch(
  [queue, () => route.fullPath],
  ([rows, path], [before, oldPath]) => {
    if (!before || path !== oldPath) {
      overview.value = false
      result.value = ''
      claimError.value = null
      selected.value = rows[0] ? keyOf(rows[0]) : ''
      if (list.value) list.value.scrollTop = 0
      return
    }
    // Keep the original ticket if the next step is still mine. New assignments
    // may have moved the next ticket, so prefer its key over the old position.
    const remaining = new Set(rows.map(keyOf))
    if (remaining.has(selected.value)) return
    const index = before.findIndex((row) => keyOf(row) === selected.value)
    const next =
      before.slice(index + 1).find((row) => remaining.has(keyOf(row))) ??
      rows[Math.max(0, index)] ??
      rows.at(-1)
    selected.value = next ? keyOf(next) : ''
  },
  { immediate: true },
)
watch(selected, () => {
  if (!overview.value) void nextTick(reveal)
})
function typeOf(item: WorkRow) {
  if (item.kind === 'agentTask' || item.kind === 'claimable') return 'task'
  return item.kind
}

const projects = computed(() => desk.data.value?.projects ?? [])
const projectList = useQuery({
  queryKey: ['projects', ''],
  enabled: computed(() => desk.isSuccess.value && !projects.value.length),
  queryFn: () => call(api.GET('/api/projects', { params: { query: {} } })),
})
const canCreate = computed(() => (projectList.data.value?.allowedActions ?? []).includes('create'))
const activity = computed(() => desk.data.value?.activity ?? [])

async function claim(item: WorkRow) {
  claimError.value = null
  if (busy.value) return
  busy.value = item.id
  try {
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
        params: { path: { project: item.project, taskId: item.id } },
      }),
    )
    succeeded(translate('done.claimed'))
    await queryClient.invalidateQueries({ queryKey: ['my'] })
  } catch (err) {
    claimError.value = err
  } finally {
    busy.value = ''
  }
}

function href(item: WorkRow) {
  const base = `/projects/${item.project}`
  if (item.kind === 'handoff') return `${base}/requirements/${item.code}`
  if (item.kind === 'bug') return `${base}/bugs/${item.code}`
  if (item.kind === 'review') return `${base}/reviews/${item.id}`
  if (item.kind === 'case') {
    const run = item.ref ?? ''
    const query = item.code ? `?case=${encodeURIComponent(item.code)}` : ''
    return `${base}/test-runs/${run}${query}`
  }
  if (item.kind === 'blocker') return `${base}/blockers`
  return `${base}/tasks/${item.id}`
}

function statusText(item: WorkRow) {
  if (item.kind === 'handoff' && te(`requirements.handoffStatus.${item.status}`))
    return t(`requirements.handoffStatus.${item.status}`)
  if (item.kind === 'handoff' || item.kind === 'bug') return t(`my.step.${item.status}`)
  if (item.kind === 'claimable' && item.blocked) return t('my.blocked')
  if (item.kind === 'task' || item.kind === 'agentTask' || item.kind === 'claimable') {
    const key = `taskStatus.${item.status}`
    return te(key) ? t(key) : item.status
  }
  if (item.kind === 'review') {
    const key = `reviewStatus.${item.status}`
    return te(key) ? t(key) : item.status
  }
  const key = `my.item_${item.status}`
  return te(key) ? t(key) : item.status
}

function healthDot(health: string | undefined) {
  if (health === 'red') return 'bg-danger'
  if (health === 'yellow') return 'bg-warning'
  if (health === 'green') return 'bg-success'
  return ''
}

function healthText(health: string | undefined) {
  const key = `my.health_${health}`
  return health && te(key) ? t(key) : t('states.none')
}

function reasonText(list: string[] | undefined) {
  const sep = locale.value === 'en' ? ', ' : '、'
  return (list ?? [])
    .map((code) => {
      const key = `my.reason_${code}`
      return te(key) ? String(t(key)) : code
    })
    .join(sep)
}

function reviewLine(item: WorkRow) {
  const phaseKey = `phase.${item.phase ?? ''}`
  const phaseText = te(phaseKey) ? String(t(phaseKey)) : (item.phase ?? '')
  return t('my.reviewLine', {
    phase: phaseText,
    version: item.version || t('states.none'),
    count: item.count ?? 0,
    applicant: item.applicant || t('states.none'),
    time: showDate(item.at) || t('states.none'),
  })
}

function phrase(action: string, label: string, note?: ActivityNote | null) {
  if (action === 'project.status_changed') {
    const key = `my.status_${label}`
    if (te(key)) label = String(t(key))
  }
  return activityPhrase(action, label, translate, te, note)
}
</script>

<template>
  <WorkbenchPage class="personal-desk" split :title="t('my.title')">
    <template #actions>
      <span
        v-if="result"
        role="status"
        class="inline-flex items-center gap-1.5 text-sm text-success"
        ><CheckCircle2 :size="16" />{{ result }}</span
      >
      <Button v-if="canReturn" variant="ghost" @click="router.back()">
        <span class="flex items-center gap-1.5"><ArrowLeft :size="16" />{{ t('my.back') }}</span>
      </Button>
      <Button
        v-if="current && desk.isSuccess.value"
        variant="ghost"
        data-testid="work-overview"
        :aria-pressed="overview"
        @click="overview = !overview"
      >
        <span class="flex items-center gap-2"><Activity :size="16" />{{ t('my.overview') }}</span>
      </Button>
      <Button variant="ghost" :disabled="desk.isFetching.value" @click="desk.refetch()">
        <span class="flex items-center gap-1.5"
          ><RefreshCw class="size-3.5" />{{ t('my.reload') }}</span
        >
      </Button>
    </template>
    <template #tabs>
      <div class="flex flex-wrap items-center justify-between gap-x-3 border-b border-line">
        <div v-tab-rail="tab" class="tab-strip flex flex-wrap gap-x-6">
          <button
            v-for="name in tabs"
            :key="name"
            type="button"
            :aria-pressed="tab === name"
            class="flex items-center gap-2 border-b-2 px-1 py-2.5 text-sm font-semibold hover:text-primary"
            :class="tab === name ? 'border-primary text-primary' : 'border-transparent text-muted'"
            @click="selectTab(name)"
          >
            {{ t(`my.${name}`) }}
            <span
              v-if="name !== 'created' && name !== 'done' && counts"
              class="min-w-5 rounded-md px-1.5 py-0.5 text-xs tabular-nums"
              :class="tab === name ? 'bg-primary-soft' : 'bg-white'"
              ><CountText :value="counts[name] ?? 0"
            /></span>
          </button>
        </div>
        <div
          class="flex min-w-[min(100%,25rem)] flex-1 flex-wrap items-center justify-end gap-2 py-1.5"
        >
          <div class="min-w-40 max-w-64 flex-1">
            <SearchField
              :model-value="filters.q"
              maxlength="200"
              :label="t('my.search')"
              @search="setQuery({ q: $event || undefined })"
            />
          </div>
          <div v-if="projects.length > 1 || filters.project" class="w-44">
            <Select
              :model-value="queueProject"
              :aria-label="t('my.allProjects')"
              @update:model-value="
                setQuery({ project: $event || filters.project, scope: $event ? undefined : 'all' })
              "
            >
              <option value="">{{ t('my.allProjects') }}</option>
              <option v-for="p in projects" :key="p.id" :value="p.code">{{ p.name }}</option>
            </Select>
          </div>
          <button
            v-if="filtered"
            type="button"
            class="px-1 text-sm text-primary hover:underline"
            @click="clear"
          >
            {{ t('my.clear') }}
          </button>
        </div>
      </div>
      <div v-if="types.length" class="mt-3 flex flex-wrap items-center gap-1 text-sm">
        <button type="button" class="filter-chip" :aria-pressed="!category" @click="selectType()">
          {{ t('my.all') }}
        </button>
        <button
          v-for="name in types"
          :key="name"
          type="button"
          class="filter-chip"
          :aria-pressed="category === buckets[name]"
          @click="selectType(name)"
        >
          {{ tab === 'todos' ? t(`my.${name}`) : t(`my.type.${buckets[name]}`) }}
          <CountText
            v-if="tab === 'todos' && counts"
            class="ml-1 text-xs"
            :value="counts[name] ?? 0"
          />
        </button>
        <label v-if="taskOnly" class="ml-auto flex items-center gap-1.5 text-sm">
          <input
            type="checkbox"
            :checked="sprint"
            @change="setQuery({ sprint: sprint ? undefined : 'current' })"
          />
          {{ t('my.sprintOnly') }}
        </label>
      </div>
    </template>
    <div ref="list" class="desk-list">
      <AsyncState :pending="desk.isPending.value" :error="desk.error.value" @retry="desk.refetch()">
        <Alert v-if="claimError" class="mb-3">{{ plainError(translate, claimError) }}</Alert>
        <EmptyState v-if="groups.length === 0">
          <p>{{ t(empty) }}</p>
          <RouterLink
            v-if="projects.length === 0 && canCreate"
            class="go-person"
            to="/projects?create=1"
            >{{ t('projects.create') }}</RouterLink
          >
        </EmptyState>
        <section v-for="group in groups" :key="group.project" class="desk-group">
          <h2
            class="flex min-h-[46px] items-center gap-2 border-b border-line px-4 py-2 text-base font-semibold text-ink"
          >
            <FolderKanban :size="17" class="shrink-0 text-muted" />
            <RouterLink
              class="quiet-link wrap-anywhere hover:text-primary"
              :to="'/projects/' + group.project"
              >{{ group.projectName }}</RouterLink
            >
          </h2>
          <TransitionGroup tag="ul" name="queue" class="relative">
            <li
              v-for="item in group.items"
              :key="keyOf(item)"
              class="desk-row text-sm"
              :class="{ chosen: !overview && selected === keyOf(item) }"
              :data-work-code="item.code"
            >
              <component
                :is="symbols[typeOf(item)]"
                :size="16"
                :stroke-width="1.5"
                class="mt-0.5 shrink-0 self-start"
                :class="
                  item.kind === 'bug'
                    ? 'text-danger'
                    : item.kind === 'handoff'
                      ? 'text-primary'
                      : 'text-muted'
                "
                aria-hidden="true"
              />
              <div class="min-w-0 flex-1">
                <button
                  v-if="previewable(item)"
                  type="button"
                  class="desk-title text-left font-medium"
                  :aria-pressed="!overview && selected === keyOf(item)"
                  :aria-controls="overview ? undefined : 'work-detail'"
                  @click="choose(item)"
                >
                  {{ item.title }}
                </button>
                <RouterLink
                  v-else
                  class="quiet-link font-medium hover:text-primary hover:underline"
                  :to="href(item)"
                  >{{ item.kind === 'review' ? reviewLine(item) : item.title }}</RouterLink
                >
                <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
                  <span>{{ t(`my.type.${typeOf(item)}`) }}</span>
                  <RouterLink
                    v-if="item.code && item.kind !== 'review'"
                    class="quiet-link relative tabular-nums hover:text-primary hover:underline"
                    :to="href(item)"
                    >{{ item.taskRef || item.code }}</RouterLink
                  >
                  <span v-if="tab === 'agentTasks'" class="[overflow-wrap:anywhere]">{{
                    item.ref
                  }}</span>
                  <span v-if="tab === 'done' && item.outcome" class="text-success">{{
                    t('my.lastAction', {
                      result: t(`my.outcome.${item.outcome.replace('.', '_')}`),
                    })
                  }}</span>
                  <span v-if="tab === 'done' && (item.count ?? 0) > 1">{{
                    t('my.times', { count: item.count })
                  }}</span>
                  <span v-if="item.at && item.kind !== 'review'" :title="item.at">
                    {{
                      t(
                        tab === 'done'
                          ? 'my.handled'
                          : tab === 'created'
                            ? 'my.started'
                            : 'my.updated',
                      )
                    }}
                    {{ showWhen(item.at, new Date(), t('time.yesterday')) }}
                  </span>
                  <span v-if="item.dueOn" :class="item.overdue ? 'font-medium text-danger' : ''">
                    {{
                      item.kind === 'blocker' ? '' : t(item.overdue ? 'my.overdue' : 'my.deadline')
                    }}
                    {{ showDate(item.dueOn) }}
                  </span>
                  <span
                    v-if="history && item.handler"
                    class="font-medium text-ink [overflow-wrap:anywhere]"
                  >
                    {{ t('my.handler') }}
                    <ActorName :name="item.handler" :kind="item.handlerAgent ? 'agent' : 'human'" />
                  </span>
                  <span v-if="item.environment" class="[overflow-wrap:anywhere]">{{
                    t('my.environment', { name: item.environment })
                  }}</span>
                </div>
                <p
                  v-if="item.handoffNote"
                  class="mt-1 line-clamp-2 text-xs leading-5 [overflow-wrap:anywhere]"
                  :class="item.status === 'returned' ? 'text-danger' : 'text-muted'"
                  :title="item.handoffNote"
                >
                  {{ item.status === 'returned' ? t('my.returnReason') : t('my.handoffNote')
                  }}{{ item.handoffNote }}
                </p>
              </div>
              <span
                class="work-status shrink-0 rounded-md px-2 py-1 text-xs font-medium"
                :data-status="item.blocked ? 'blocked' : item.status"
                :title="item.blocked ? item.blockReason : undefined"
                >{{ statusText(item) }}</span
              >
              <Button
                v-if="item.kind === 'claimable'"
                data-testid="claim-task"
                :pending="busy === item.id"
                :disabled="!!busy || item.blocked"
                @click="claim(item)"
                >{{ t('my.claim') }}</Button
              >
              <ChevronRight
                v-else-if="previewable(item)"
                :size="16"
                class="row-arrow shrink-0"
                aria-hidden="true"
              />
              <RouterLink
                v-else
                :to="href(item)"
                class="shrink-0 px-2 text-sm font-medium text-primary hover:underline"
                >{{ t('my.view') }}</RouterLink
              >
            </li>
          </TransitionGroup>
        </section>
        <ListPager
          :offset="offset"
          :total="desk.data.value?.total"
          :page-size="pageSize"
          @update:offset="setOffset"
        />
      </AsyncState>
    </div>
    <template #aside>
      <div
        v-if="current && !overview && desk.isSuccess.value"
        id="work-detail"
        class="desk-inspector"
      >
        <div
          class="flex min-h-[46px] items-center gap-2 border-b border-line px-4 py-2 text-sm text-muted"
        >
          <span class="min-w-0 truncate"
            >{{ current.projectName }} · {{ current.taskRef || current.code }}</span
          >
          <span class="ml-auto shrink-0 text-xs tabular-nums"
            >{{ position + 1 }} / {{ queue.length }}</span
          >
          <button
            type="button"
            class="icon-button"
            :disabled="position === 0"
            :aria-label="t('my.previous')"
            :title="t('my.previous')"
            @click="choose(queue[position - 1])"
          >
            <ChevronLeft />
          </button>
          <button
            type="button"
            class="icon-button"
            :disabled="position === queue.length - 1"
            :aria-label="t('my.next')"
            :title="t('my.next')"
            @click="choose(queue[position + 1])"
          >
            <ChevronRight />
          </button>
        </div>
        <section :key="tab + keyOf(current)" class="desk-content">
          <div class="mb-3 flex items-center gap-3 text-xs">
            <span
              class="work-status rounded-md px-2 py-1 font-medium"
              :data-status="current.status"
              >{{ statusText(current) }}</span
            >
            <span v-if="current.environment" class="text-muted">{{
              t('my.environment', { name: current.environment })
            }}</span>
            <RouterLink
              class="ml-auto inline-flex shrink-0 items-center gap-1 hover:underline"
              :to="href(current)"
              >{{ t('my.original') }}<ArrowUpRight :size="14"
            /></RouterLink>
          </div>
          <h2 class="mb-4 text-base font-semibold text-ink" aria-live="polite">
            <RouterLink class="quiet-link hover:text-primary" :to="href(current)">{{
              current.title
            }}</RouterLink>
          </h2>
          <WorkPanel
            v-model:evidence="drafts[current.id]"
            :item="current"
            :read-only="history"
            @completed="delete drafts[$event]"
            @returned="result = $event"
            @refresh="desk.refetch()"
          />
        </section>
      </div>
      <div v-else-if="desk.isSuccess.value" class="space-y-5 p-5 [overflow-wrap:anywhere]">
        <section>
          <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.myProjects') }}</h2>
          <p v-if="projects.length === 0" class="text-sm text-muted">{{ t('my.noProjects') }}</p>
          <ul v-else class="space-y-2">
            <li v-for="item in projects" :key="item.id">
              <RouterLink
                class="block rounded-lg border border-line bg-white p-3 text-sm hover:border-primary"
                :to="`/projects/${item.code}`"
              >
                <span
                  class="block font-medium text-ink lg:line-clamp-2 lg:wrap-anywhere"
                  :title="item.name"
                  >{{ item.name }}</span
                >
                <span class="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted">
                  <span
                    v-if="healthDot(item.health)"
                    class="inline-block h-2.5 w-2.5 rounded-full"
                    :class="healthDot(item.health)"
                    :title="reasonText(item.healthReasons)"
                  />
                  {{ healthText(item.health) }}
                  <span v-if="item.currentVersion">· {{ item.currentVersion }}</span>
                  ·
                  {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
                  <span class="ml-auto whitespace-nowrap tabular-nums"
                    >{{ t('my.todos') }} {{ item.myTodoCount ?? 0 }}</span
                  >
                </span>
              </RouterLink>
            </li>
          </ul>
        </section>
        <section>
          <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.activity') }}</h2>
          <p v-if="activity.length === 0" class="text-sm text-muted">{{ t('states.none') }}</p>
          <ul v-else class="divide-y divide-line text-sm">
            <li
              v-for="row in activity"
              :key="row.id"
              class="flex items-baseline justify-between gap-3 py-2"
            >
              <span>
                <ActorName :name="row.actorName" :kind="row.actorKind" :owner="row.ownerName" />
                {{ phrase(row.action, row.label, row.note) }}
              </span>
              <time class="shrink-0 text-xs tabular-nums text-muted" :datetime="row.createdAt">{{
                showWhen(row.createdAt, new Date(), t('time.yesterday'))
              }}</time>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </WorkbenchPage>
</template>

<style scoped>
.personal-desk :deep(.desk-grid) {
  min-height: 0;
  border: 1px solid var(--color-line);
  border-radius: var(--radius-card);
  background: white;
  overflow: clip;
}
@media (min-width: 1024px) {
  .personal-desk {
    display: flex;
    flex-direction: column;
    height: max(560px, calc(100dvh - 104px));
  }
  .personal-desk :deep(.desk-grid) {
    flex: 1;
    grid-template-columns: minmax(0, 1.3fr) minmax(24rem, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }
  .personal-desk :deep(.desk-grid > aside) {
    overflow: auto;
    border-left: 1px solid var(--color-line);
    background: #fbfcfe;
  }
  .desk-list,
  .desk-inspector {
    height: 100%;
  }
  .desk-list,
  .desk-content {
    overflow: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
  }
  .desk-list {
    scroll-padding-bottom: 64px;
  }
}
.desk-inspector {
  display: flex;
  flex-direction: column;
}
.desk-list :deep(.empty-next) {
  min-height: 80%;
  place-content: center;
  justify-items: center;
  border: 0;
}
.desk-list :deep(.empty-copy) {
  justify-items: center;
}
.desk-inspector .icon-button {
  width: 28px;
  height: 28px;
  justify-content: center;
  border: 1px solid var(--color-line);
  border-radius: var(--radius-control);
}
.desk-inspector .icon-button:disabled {
  color: var(--color-faint);
  background: none;
}
.desk-content {
  padding: 18px 20px;
  overflow-wrap: anywhere;
}
@media (prefers-reduced-motion: no-preference) {
  .desk-content {
    animation: show-ticket var(--duration-pop) var(--ease-enter);
  }
}
@keyframes show-ticket {
  from {
    opacity: 0.4;
    transform: translateX(-8px);
  }
}
.desk-group + .desk-group {
  border-top: 1px solid var(--color-line);
}
.desk-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 13px 16px;
  border-bottom: 1px solid var(--color-line);
  overflow-wrap: anywhere;
  transition: background-color var(--duration-micro) var(--ease-enter);
}
.desk-row:has(.desk-title) {
  cursor: pointer;
}
.desk-row:has(.desk-title:focus-visible) {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
}
.desk-row:hover {
  background: var(--color-canvas);
}
.desk-row.chosen {
  background: var(--color-primary-soft);
  box-shadow: inset 3px 0 var(--color-primary);
}
.desk-title {
  display: block;
  overflow-wrap: anywhere;
}
.desk-title::after {
  content: '';
  position: absolute;
  inset: 0;
}
.row-arrow {
  color: var(--color-faint);
  transition: color var(--duration-micro) var(--ease-enter);
}
.chosen .row-arrow,
.desk-title:hover {
  color: var(--color-primary);
}
.queue-move {
  transition: transform var(--duration-row) var(--ease-enter);
}
.queue-leave-active {
  position: absolute;
  width: 100%;
  pointer-events: none;
  transition: opacity var(--duration-page) var(--ease-leave);
}
.queue-leave-to {
  opacity: 0;
}
.work-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
  background: var(--color-canvas);
  color: var(--color-muted);
}
.work-status::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.work-status:is([data-status='passed'], [data-status='closed'], [data-status='accepted']) {
  color: #08795d;
  background: #e8f7f1;
}
.work-status:is(
  [data-status='verify'],
  [data-status='pending'],
  [data-status='retest'],
  [data-status='testing'],
  [data-status='verified'],
  [data-status='in_progress']
) {
  color: var(--color-primary);
  background: var(--color-primary-soft);
}
.work-status:is([data-status='active'], [data-status='returned'], [data-status='blocked']) {
  color: var(--color-danger);
  background: color-mix(in srgb, var(--color-danger) 7%, white);
}
.work-status:is([data-status='release'], [data-status='ready'], [data-status='confirm']) {
  color: #975508;
  background: color-mix(in srgb, var(--color-warning) 8%, white);
}
.filter-chip {
  border: 1px solid transparent;
  padding: 4px 8px;
  border-radius: var(--radius-control);
  color: var(--color-muted);
}
.filter-chip:hover {
  background: white;
}
.filter-chip[aria-pressed='true'] {
  color: var(--color-primary-hover);
  font-weight: 500;
  border-color: color-mix(in srgb, var(--color-primary) 25%, white);
  background: var(--color-primary-soft);
}
</style>
