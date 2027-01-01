<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import { RefreshCw, ChevronDown } from '@lucide/vue'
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
const queryClient = useQueryClient()
const claimError = ref<unknown>(null)
const busy = ref('')
const expanded = ref('')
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
const filtered = computed(
  () => !!(filters.value.q || filters.value.project || category.value || sprint.value),
)
const params = computed(() => ({
  kind: tab.value,
  project: filters.value.project,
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
    project: undefined,
    category: undefined,
    sprint: undefined,
  })
}
function keyOf(item: WorkRow) {
  return [item.project, item.kind, item.id, item.ref].join(':')
}
watch(
  () => route.fullPath,
  () => {
    expanded.value = ''
    claimError.value = null
  },
)
watch(groups, (list) => {
  if (!list.some((g) => g.items.some((item) => keyOf(item) === expanded.value))) expanded.value = ''
})
function typeOf(item: WorkRow) {
  if (item.kind === 'agentTask' || item.kind === 'claimable') return 'task'
  return item.kind
}
function inline(item: WorkRow) {
  return tab.value === 'todos' && ['handoff', 'bug', 'task'].includes(item.kind)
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
  <WorkbenchPage :title="t('my.title')">
    <template #actions>
      <Button variant="ghost" :disabled="desk.isFetching.value" @click="desk.refetch()">
        <span class="flex items-center gap-1.5"
          ><RefreshCw class="size-3.5" />{{ t('my.reload') }}</span
        >
      </Button>
    </template>
    <template #tabs>
      <div class="flex flex-wrap gap-x-6 border-b border-line">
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
            >{{ counts[name] ?? 0 }}</span
          >
        </button>
      </div>
    </template>
    <div class="mb-4 space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <div class="min-w-48 flex-1">
          <SearchField
            :model-value="filters.q"
            maxlength="200"
            :label="t('my.search')"
            @search="setQuery({ q: $event || undefined })"
          />
        </div>
        <div v-if="projects.length > 1 || filters.project" class="w-44">
          <Select
            :model-value="filters.project"
            :aria-label="t('my.allProjects')"
            @update:model-value="setQuery({ project: $event || undefined })"
          >
            <option value="">{{ t('my.allProjects') }}</option>
            <option v-for="p in projects" :key="p.id" :value="p.code">{{ p.name }}</option>
          </Select>
        </div>
        <label v-if="taskOnly" class="flex items-center gap-1.5 text-sm">
          <input
            type="checkbox"
            :checked="sprint"
            @change="setQuery({ sprint: sprint ? undefined : 'current' })"
          />
          {{ t('my.sprintOnly') }}
        </label>
        <button
          v-if="filtered"
          type="button"
          class="px-1 text-sm text-primary hover:underline"
          @click="clear"
        >
          {{ t('my.clear') }}
        </button>
      </div>
      <div v-if="types.length" class="flex flex-wrap gap-1.5 text-xs">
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
          <span v-if="tab === 'todos' && counts" class="ml-1 tabular-nums">{{
            counts[name] ?? 0
          }}</span>
        </button>
      </div>
    </div>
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
      <section v-for="group in groups" :key="group.project" class="mb-5">
        <h2 class="mb-2 text-base font-semibold text-ink">{{ group.projectName }}</h2>
        <ul class="divide-y divide-line rounded-lg border border-line bg-white">
          <li
            v-for="item in group.items"
            :key="keyOf(item)"
            class="text-sm"
            :data-work-code="item.code"
          >
            <div
              class="flex items-center gap-3 rounded-lg p-3 hover:bg-canvas"
              :class="expanded === keyOf(item) ? 'bg-primary-soft' : ''"
            >
              <div class="min-w-0 flex-1">
                <div class="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
                  <span
                    class="font-medium"
                    :class="
                      item.kind === 'bug'
                        ? 'text-danger'
                        : item.kind === 'handoff'
                          ? 'text-primary'
                          : ''
                    "
                    >{{ t(`my.type.${typeOf(item)}`) }}</span
                  >
                  <RouterLink
                    v-if="item.code && item.kind !== 'review'"
                    class="hover:underline"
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
                <RouterLink
                  class="quiet-link font-medium text-ink [overflow-wrap:anywhere] hover:text-primary hover:underline"
                  :to="href(item)"
                  >{{ item.kind === 'review' ? reviewLine(item) : item.title }}</RouterLink
                >
                <p
                  v-if="item.handoffNote && expanded !== keyOf(item)"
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
              <button
                v-else-if="inline(item)"
                type="button"
                :aria-expanded="expanded === keyOf(item)"
                class="inline-flex shrink-0 items-center gap-1 rounded-md bg-primary-soft px-2.5 py-1.5 text-sm font-medium text-primary hover:underline"
                @click="expanded = expanded === keyOf(item) ? '' : keyOf(item)"
              >
                {{ t(expanded === keyOf(item) ? 'my.collapse' : 'my.process')
                }}<ChevronDown
                  class="size-3.5"
                  :class="expanded === keyOf(item) ? 'rotate-180' : ''"
                />
              </button>
              <RouterLink
                v-else
                :to="href(item)"
                class="shrink-0 px-2 text-sm font-medium text-primary hover:underline"
                >{{ t('my.view') }}</RouterLink
              >
            </div>
            <WorkPanel
              v-if="inline(item) && expanded === keyOf(item)"
              :item="item"
              @saved="expanded = ''"
              @refresh="desk.refetch()"
            />
          </li>
        </ul>
      </section>
      <ListPager
        :offset="offset"
        :total="desk.data.value?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </AsyncState>
    <template #aside>
      <section>
        <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.myProjects') }}</h2>
        <p v-if="projects.length === 0" class="text-sm text-muted">{{ t('my.noProjects') }}</p>
        <ul v-else class="space-y-2">
          <li v-for="item in projects" :key="item.id">
            <RouterLink
              class="block rounded-lg border border-line bg-white p-3 text-sm"
              :to="`/projects/${item.code}`"
            >
              <span
                class="block font-medium text-ink lg:line-clamp-2 lg:wrap-anywhere"
                :title="item.name"
                >{{ item.name }}</span
              >
              <span class="mt-1 flex items-center gap-2 text-muted">
                <span
                  v-if="healthDot(item.health)"
                  class="inline-block h-2.5 w-2.5 rounded-full"
                  :class="healthDot(item.health)"
                  :title="reasonText(item.healthReasons)"
                />
                {{ healthText(item.health) }}
                ·
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
                · {{ t('my.todos') }} {{ item.myTodoCount ?? 0 }}
              </span>
            </RouterLink>
          </li>
        </ul>
      </section>
      <section>
        <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.activity') }}</h2>
        <p v-if="activity.length === 0" class="text-sm text-muted">{{ t('states.none') }}</p>
        <ul v-else class="space-y-2 text-sm">
          <li v-for="row in activity" :key="row.id">
            <span>
              <ActorName :name="row.actorName" :kind="row.actorKind" :owner="row.ownerName" />
              {{ phrase(row.action, row.label, row.note) }}
            </span>
            <span class="ml-2 text-muted">{{
              showWhen(row.createdAt, new Date(), t('time.yesterday'))
            }}</span>
          </li>
        </ul>
      </section>
    </template>
  </WorkbenchPage>
</template>

<style scoped>
.work-status {
  background: var(--color-canvas);
  color: var(--color-muted);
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
  color: var(--color-warning);
  background: color-mix(in srgb, var(--color-warning) 8%, white);
}
.filter-chip {
  border: 1px solid var(--color-line);
  padding: 5px 10px;
  border-radius: 6px;
  background: white;
  color: var(--color-muted);
}
.filter-chip:hover,
.filter-chip[aria-pressed='true'] {
  color: var(--color-primary);
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
}
</style>
