<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import RequestReviewDialog from '@/components/RequestReviewDialog.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Label from '@/components/ui/label.vue'
import Tabs from '@/components/ui/tabs.vue'
import { canManageProject, errorText } from '@/lib/errors'
import { projectWritable } from '@/lib/phases'
import { sprintWithVersion, sameSprintName } from '@/lib/sprintLabel'
import { notify, succeeded } from '@/lib/toast'
import { layoutBurndown } from './burndown'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function itemLabel(item: { kind: string; code: string; name: string; requirement?: string }) {
  if (item.requirement && (item.kind === 'task' || item.kind === 'bug')) {
    return `${item.requirement}/${item.code} ${item.name}`
  }
  return `${item.code} ${item.name}`
}
const project = computed(() => String(route.params.project))
const sprintId = computed(() => String(route.params.sprintId))
const tab = computed(() => (typeof route.query.tab === 'string' ? route.query.tab : 'plan'))
const error = ref<unknown>(null)
const picked = ref<string[]>([])
const showClose = ref(false)
const move = ref('next')
const metric = ref<'tasks' | 'hours'>('tasks')
const chartHost = ref<HTMLElement | null>(null)
const chartWidth = ref(360)
const chartHeight = 160
let chartObserver: ResizeObserver | undefined

function applyChartWidth(width: number) {
  chartWidth.value = width > 0 ? Math.round(width) : 360
}

function observeChart(el: HTMLElement | null) {
  chartObserver?.disconnect()
  chartObserver = undefined
  if (!el || typeof ResizeObserver === 'undefined') {
    applyChartWidth(0)
    return
  }
  applyChartWidth(el.clientWidth)
  const observer = new ResizeObserver((entries) => {
    applyChartWidth(entries[0]?.contentRect.width ?? 0)
  })
  observer.observe(el)
  chartObserver = observer
}

watch(chartHost, (el) => observeChart(el))
onUnmounted(() => chartObserver?.disconnect())
const askOpen = ref(false)
const askPhase = ref('')
const reviewNotes = ref('')
const wentWell = ref('')
const improve = ref('')
const actions = ref('')

const { data: info } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: sprint,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints', sprintId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints/{sprintId}', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
      }),
    ),
})
const { data: sprintList } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints', { params: { path: { project: project.value } } }),
    ),
})
const { data: plan } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints', sprintId.value, 'plan']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints/{sprintId}/plan', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
      }),
    ),
})
const { data: burndown } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints', sprintId.value, 'burndown']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints/{sprintId}/burndown', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
      }),
    ),
  enabled: computed(() => tab.value === 'burndown'),
})
const { data: review } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints', sprintId.value, 'review']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints/{sprintId}/review', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
      }),
    ),
  enabled: computed(() => tab.value === 'review' || tab.value === 'retro'),
})

const manager = computed(
  () => projectWritable(info.value?.status) && info.value?.myRole === 'manager',
)
const canManage = computed(() => canManageProject(info.value))
const closed = computed(() => sprint.value?.status === 'closed')
const tabs = computed(() => [
  { id: 'plan', label: t('sprint.plan') },
  { id: 'board', label: t('sprint.board') },
  { id: 'burndown', label: t('sprint.burndown') },
  { id: 'review', label: t('sprint.review') },
  { id: 'retro', label: t('sprint.retro') },
])
const columns = [
  { id: 'not_started', statuses: ['not_started', 'active'] },
  { id: 'in_progress', statuses: ['in_progress'] },
  { id: 'pending_review', statuses: ['pending_review', 'resolved'] },
  { id: 'passed', statuses: ['passed', 'closed'] },
]
const openWork = computed(() =>
  (plan.value?.scheduled ?? []).filter((item) =>
    item.kind === 'bug'
      ? item.status === 'active'
      : item.status === 'not_started' || item.status === 'in_progress',
  ),
)
const waitingCount = computed(
  () =>
    (plan.value?.scheduled ?? []).filter(
      (item) => item.kind === 'task' && item.status === 'pending_review',
    ).length,
)
const asideRows = computed(() => {
  const row = sprint.value
  if (!row) return []
  const rows: { label: string; value: string }[] = []
  if (row.version) rows.push({ label: String(t('sprints.version')), value: row.version })
  if (row.startsOn || row.endsOn) {
    rows.push({ label: String(t('sprints.dates')), value: `${row.startsOn} – ${row.endsOn}` })
  }
  if (row.status) {
    rows.push({ label: String(t('sprints.status')), value: String(t(`sprints.${row.status}`)) })
  }
  if (row.goal) rows.push({ label: String(t('sprints.goal')), value: row.goal })
  if (plan.value) {
    rows.push({ label: String(t('sprints.colHours')), value: String(plan.value.estimateHours) })
  }
  const people = plan.value?.people ?? []
  if (people.length > 0) {
    rows.push({ label: String(t('sprint.people')), value: people.join('、') })
  }
  return rows
})

watch(sprint, (value) => {
  if (!value) return
  reviewNotes.value = value.reviewNotes
  wentWell.value = value.wentWell
  improve.value = value.improve
  actions.value = value.actions
})

function setTab(next: string) {
  void router.replace({ query: { ...route.query, tab: next } })
}

function toggle(id: string, on: boolean) {
  picked.value = on ? [...picked.value, id] : picked.value.filter((item) => item !== id)
}

function chosen(items: { id: string; kind: string }[], kind: string) {
  return items
    .filter((item) => item.kind === kind && picked.value.includes(item.id))
    .map((item) => item.id)
}

async function changeItems(into: boolean) {
  error.value = null
  const source = into ? (plan.value?.unscheduled ?? []) : (plan.value?.scheduled ?? [])
  const tasks = chosen(source, 'task')
  const bugs = chosen(source, 'bug')
  try {
    await call(
      api.POST('/api/projects/{project}/sprints/{sprintId}/items', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
        body: {
          addTasks: into ? tasks : [],
          addBugs: into ? bugs : [],
          removeTasks: into ? [] : tasks,
          removeBugs: into ? [] : bugs,
        },
      }),
    )
    picked.value = []
    await invalidateProject(project.value)
    if (into && (tasks.length > 0 || bugs.length > 0)) {
      succeeded(String(t('sprint.added')))
    }
    if (!into && (tasks.length > 0 || bugs.length > 0)) {
      notify(String(t('sprint.removed')), {
        undo: async () => {
          try {
            await call(
              api.POST('/api/projects/{project}/sprints/{sprintId}/items', {
                params: { path: { project: project.value, sprintId: sprintId.value } },
                body: { addTasks: tasks, addBugs: bugs, removeTasks: [], removeBugs: [] },
              }),
            )
            await invalidateProject(project.value)
          } catch (err) {
            error.value = err
          }
        },
      })
    }
  } catch (err) {
    error.value = err
  }
}

async function start() {
  if (!sprint.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/sprints/{sprintId}/start', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
        body: { rowVersion: sprint.value.rowVersion },
      }),
    )
    succeeded(String(t('sprint.started')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

async function close() {
  if (!sprint.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/sprints/{sprintId}/close', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
        body: {
          move: openWork.value.length ? move.value : '',
          rowVersion: sprint.value.rowVersion,
        },
      }),
    )
    showClose.value = false
    succeeded(String(t('sprint.closedDone')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

async function saveNotes() {
  if (!sprint.value) return
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/sprints/{sprintId}', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
        body: {
          rowVersion: sprint.value.rowVersion,
          reviewNotes: reviewNotes.value,
          wentWell: wentWell.value,
          improve: improve.value,
          actions: actions.value,
        },
      }),
    )
    await invalidateProject(project.value)
    succeeded(String(t('actions.saved')))
  } catch (err) {
    error.value = err
  }
}

async function toTasks() {
  error.value = null
  try {
    await saveNotes()
    if (error.value) return
    await call(
      api.POST('/api/projects/{project}/sprints/{sprintId}/actions', {
        params: { path: { project: project.value, sprintId: sprintId.value } },
      }),
    )
    await invalidateProject(project.value)
    succeeded(String(t('sprint.turned')))
  } catch (err) {
    error.value = err
  }
}

const askRows = computed(() =>
  (review.value?.phases ?? [])
    .filter((row) => row.ready && row.phase === askPhase.value)
    .map((row) => ({ code: row.requirement, name: row.name })),
)

function openReview(phase: string) {
  askPhase.value = phase
  askOpen.value = true
}

function sprintNumber(code: string) {
  const n = Number(code.replace(/^S/i, ''))
  return Number.isFinite(n) ? n : 0
}

const mention = computed(() => {
  const row = sprint.value
  if (!row) return ''
  return row.version ? `${row.version} ${row.code}` : row.code
})

const laterPlanned = computed(() => {
  const current = sprint.value
  if (!current) return null
  return (
    (sprintList.value?.items ?? [])
      .filter(
        (item) =>
          item.version === current.version &&
          item.status === 'planning' &&
          sprintNumber(item.code) > sprintNumber(current.code),
      )
      .sort((a, b) => sprintNumber(a.code) - sprintNumber(b.code))[0] ?? null
  )
})

const newSprintCode = computed(() => {
  const current = sprint.value
  if (!current) return ''
  const numbers = (sprintList.value?.items ?? [])
    .filter((item) => item.version === current.version)
    .map((item) => sprintNumber(item.code))
  const max = numbers.length ? Math.max(...numbers) : sprintNumber(current.code)
  return `S${max + 1}`
})

const readyPhases = computed(() => {
  const seen: { phase: string; count: number }[] = []
  for (const row of review.value?.phases ?? []) {
    if (!row.ready) continue
    const found = seen.find((item) => item.phase === row.phase)
    if (found) found.count += 1
    else seen.push({ phase: row.phase, count: 1 })
  }
  return seen
})

function openClose() {
  move.value = laterPlanned.value ? 'next' : 'unscheduled'
  showClose.value = true
}

async function asked(id: string) {
  askOpen.value = false
  succeeded(String(t('sprint.asked')))
  await router.push(`/projects/${project.value}/reviews/${id}`)
}

function statusText(kind: string, status: string) {
  if (kind === 'bug') return t(`sprint.bug.${status}`)
  return t(`taskStatus.${status}`)
}

const hoursFlat = computed(() => {
  const points = burndown.value ?? []
  return points.length > 0 && points.every((point) => point.remainingHours === 0)
})

const chart = computed(() => {
  const row = sprint.value
  const points = burndown.value ?? []
  if (!row || points.length === 0) return null
  if (metric.value === 'hours' && hoursFlat.value) return null
  return layoutBurndown({
    startsOn: row.startsOn ?? '',
    endsOn: row.endsOn ?? '',
    width: chartWidth.value,
    height: chartHeight,
    points: points.map((point) => ({
      day: point.day,
      value: metric.value === 'tasks' ? point.remainingTasks : point.remainingHours,
    })),
  })
})

function pointTitle(day: string, count: string) {
  const key = metric.value === 'tasks' ? 'sprint.pointTasks' : 'sprint.pointHours'
  return t(key, { day, count })
}

function nextMoveLabel() {
  const next = laterPlanned.value
  if (!next) return t('sprint.toNextNew', { code: newSprintCode.value })
  if (sameSprintName(next.code, next.name)) return t('sprint.toNextCode', { code: next.code })
  return t('sprint.toNextNamed', { code: next.code, name: next.name })
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="`/projects/${project}/sprints`"
    :missing-label="t('sprint.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="sprint"
      :crumbs="[
        { label: t('nav.sprints'), to: `/projects/${project}/sprints` },
        { label: mention },
      ]"
    >
      <template #title>
        <h1 class="text-xl font-semibold text-ink">
          {{ sprintWithVersion(sprint.version, sprint.code, sprint.name) }}
        </h1>
      </template>
      <template v-if="manager" #actions>
        <Button v-if="sprint.status === 'planning'" type="button" @click="start">{{
          t('sprint.start')
        }}</Button>
        <Button
          v-if="sprint.status === 'active'"
          variant="ghost"
          type="button"
          @click="openClose"
          >{{ t('sprint.close') }}</Button
        >
      </template>
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <Tabs :model-value="tab" :tabs="tabs" @update:model-value="setTab" />

      <div v-if="tab === 'plan'" class="space-y-3">
        <p v-if="closed" class="text-sm text-muted">{{ t('sprint.readonly') }}</p>
        <div class="grid gap-4 md:grid-cols-2">
          <section class="flex flex-col rounded-lg border border-line bg-white">
            <header class="flex items-center justify-between border-b border-line px-4 py-3">
              <h2 class="text-sm font-medium">{{ t('sprint.unscheduled') }}</h2>
              <span class="text-sm text-muted">{{ plan?.unscheduled.length ?? 0 }}</span>
            </header>
            <div class="flex-1 px-4 py-3">
              <label
                v-for="item in plan?.unscheduled ?? []"
                :key="item.id"
                class="mb-2 flex items-center gap-2 text-sm"
              >
                <input
                  type="checkbox"
                  :name="`add-${item.id}`"
                  :disabled="closed"
                  :checked="picked.includes(item.id)"
                  @change="toggle(item.id, ($event.target as HTMLInputElement).checked)"
                />
                <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
                ·
                <span
                  v-if="item.kind === 'task' && item.blocked"
                  class="status status-compact"
                  data-status="blocked"
                  :title="item.blockReason"
                  >{{ t('sprint.blocked') }}</span
                >
                <span v-else class="status status-compact" :data-status="item.status">
                  <StatusIcon :status="item.status" />
                  {{ statusText(item.kind, item.status) }}
                </span>
              </label>
            </div>
            <footer v-if="!closed" class="border-t border-line px-4 py-3">
              <Button type="button" @click="changeItems(true)">{{ t('sprint.add') }}</Button>
            </footer>
          </section>
          <section class="flex flex-col rounded-lg border border-line bg-white">
            <header class="flex items-center justify-between border-b border-line px-4 py-3">
              <h2 class="text-sm font-medium">{{ t('sprint.scheduled') }}</h2>
              <span class="text-sm text-muted">{{ plan?.scheduled.length ?? 0 }}</span>
            </header>
            <div class="flex-1 px-4 py-3">
              <TransitionGroup name="row" tag="div">
                <label
                  v-for="item in plan?.scheduled ?? []"
                  :key="item.id"
                  class="row-item mb-2 flex items-center gap-2 text-sm"
                >
                  <input
                    type="checkbox"
                    :name="`remove-${item.id}`"
                    :disabled="closed"
                    :checked="picked.includes(item.id)"
                    @change="toggle(item.id, ($event.target as HTMLInputElement).checked)"
                  />
                  <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
                  ·
                  <span
                    v-if="item.kind === 'task' && item.blocked"
                    class="status status-compact"
                    data-status="blocked"
                    :title="item.blockReason"
                    >{{ t('sprint.blocked') }}</span
                  >
                  <span v-else class="status status-compact" :data-status="item.status">
                    <StatusIcon :status="item.status" />
                    {{ statusText(item.kind, item.status) }}
                  </span>
                </label>
              </TransitionGroup>
            </div>
            <footer v-if="!closed" class="border-t border-line px-4 py-3">
              <Button type="button" @click="changeItems(false)">{{ t('sprint.remove') }}</Button>
            </footer>
          </section>
        </div>
      </div>

      <div v-else-if="tab === 'board'" class="space-y-3">
        <RouterLink
          class="text-sm underline"
          :to="`/projects/${project}/tasks?sprint=${sprintId}&view=board`"
          >{{ t('sprint.openBoard') }}</RouterLink
        >
        <div class="grid gap-3 md:grid-cols-4">
          <div v-for="column in columns" :key="column.id" class="rounded-lg border bg-white p-3">
            <h2 class="mb-2 text-sm font-medium">{{ t(`taskStatus.${column.id}`) }}</h2>
            <p
              v-for="item in (plan?.scheduled ?? []).filter((row) =>
                column.statuses.includes(row.status),
              )"
              :key="item.id"
              class="mb-2 text-sm"
            >
              <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
            </p>
          </div>
        </div>
      </div>

      <div v-else-if="tab === 'burndown'" class="space-y-3">
        <div class="inline-flex rounded-md border border-line bg-white p-0.5" role="group">
          <button
            type="button"
            class="h-7 rounded px-3 text-sm"
            :class="metric === 'tasks' ? 'bg-primary-soft text-primary' : 'text-muted'"
            :aria-pressed="metric === 'tasks'"
            data-testid="burndown-tasks"
            @click="metric = 'tasks'"
          >
            {{ t('sprint.tasks') }}
          </button>
          <button
            type="button"
            class="h-7 rounded px-3 text-sm"
            :class="metric === 'hours' ? 'bg-primary-soft text-primary' : 'text-muted'"
            :aria-pressed="metric === 'hours'"
            data-testid="burndown-hours"
            @click="metric = 'hours'"
          >
            {{ t('sprint.effort') }}
          </button>
        </div>
        <p
          v-if="metric === 'hours' && hoursFlat"
          data-testid="burndown-no-hours"
          class="text-sm text-muted"
        >
          {{ t('sprint.noHours') }}
        </p>
        <p v-else-if="!chart" class="text-sm text-muted">{{ t('sprint.emptyChart') }}</p>
        <template v-else>
          <div
            ref="chartHost"
            class="w-full overflow-hidden rounded-lg border bg-white"
            data-testid="burndown-frame"
          >
            <svg :viewBox="chart.viewBox" :width="chartWidth" :height="chartHeight">
              <text
                v-if="chart.showMax"
                data-testid="burndown-max"
                x="4"
                :y="chart.axisTop"
                fill="var(--color-muted)"
                font-size="12"
              >
                {{ chart.maxLabel }}
              </text>
              <text
                data-testid="burndown-zero"
                x="4"
                :y="chart.axisBase"
                fill="var(--color-muted)"
                font-size="12"
              >
                {{ chart.zeroLabel }}
              </text>
              <text
                data-testid="burndown-start"
                :x="chart.plotLeft"
                :y="chart.labelY"
                fill="var(--color-muted)"
                font-size="12"
                text-anchor="middle"
              >
                {{ chart.startLabel }}
              </text>
              <text
                data-testid="burndown-end"
                :x="chart.plotRight"
                :y="chart.labelY"
                fill="var(--color-muted)"
                font-size="12"
                text-anchor="middle"
              >
                {{ chart.endLabel }}
              </text>
              <polyline
                :points="chart.ideal"
                fill="none"
                stroke="var(--color-muted)"
                stroke-width="2"
              />
              <polyline
                :points="chart.actual"
                fill="none"
                stroke="var(--color-primary)"
                stroke-width="2"
              />
              <circle
                v-for="(point, index) in chart.points"
                :key="`${point.day}-${index}`"
                data-testid="burndown-point"
                :cx="point.x"
                :cy="point.y"
                r="4"
                fill="var(--color-primary)"
              >
                <title>{{ pointTitle(point.day, point.label) }}</title>
              </circle>
              <text
                data-testid="burndown-last"
                :x="chart.last.x"
                :y="chart.last.y"
                :text-anchor="chart.last.anchor"
                fill="var(--color-ink)"
                font-size="12"
                dominant-baseline="middle"
              >
                {{ chart.last.text }}
              </text>
            </svg>
          </div>
          <p data-testid="burndown-note" class="text-xs text-muted">
            {{ metric === 'tasks' ? t('sprint.noteTasks') : t('sprint.noteHours') }}
          </p>
        </template>
      </div>

      <div v-else-if="tab === 'review'" class="space-y-4">
        <div>
          <h2 class="mb-2 text-sm font-medium">{{ t('sprint.finishedTasks') }}</h2>
          <p v-for="item in review?.tasks ?? []" :key="item.id" class="text-sm">
            <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
          </p>
          <p v-if="(review?.tasks.length ?? 0) === 0" class="text-sm text-muted">
            {{ t('sprint.none') }}
          </p>
        </div>
        <div>
          <h2 class="mb-2 text-sm font-medium">{{ t('sprint.finishedBugs') }}</h2>
          <p v-for="item in review?.bugs ?? []" :key="item.id" class="text-sm">
            <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
          </p>
          <p v-if="(review?.bugs.length ?? 0) === 0" class="text-sm text-muted">
            {{ t('sprint.none') }}
          </p>
        </div>
        <div v-if="readyPhases.length" class="flex flex-wrap gap-2">
          <Button
            v-for="item in readyPhases"
            :key="item.phase"
            type="button"
            @click="openReview(item.phase)"
            >{{
              t('sprint.requestPhase', { phase: t(`phase.${item.phase}`), count: item.count })
            }}</Button
          >
        </div>
        <div
          v-for="phase in review?.phases ?? []"
          :key="phase.requirement + phase.phase"
          class="text-sm"
        >
          {{ phase.requirement }} {{ phase.name }} · {{ t(`phase.${phase.phase}`) }}
        </div>
        <Label for="review-notes">{{ t('sprint.review') }}</Label>
        <textarea
          id="review-notes"
          v-model="reviewNotes"
          class="w-full rounded-lg border border-line bg-white px-3 py-2 text-sm"
          rows="4"
        />
        <Button type="button" @click="saveNotes">{{ t('sprint.save') }}</Button>
      </div>

      <form v-else class="space-y-3" @submit.prevent="saveNotes">
        <Label for="went-well">{{ t('sprint.wentWell') }}</Label>
        <textarea
          id="went-well"
          v-model="wentWell"
          name="wentWell"
          class="w-full rounded-lg border border-line bg-white px-3 py-2 text-sm"
          rows="3"
        />
        <Label for="improve">{{ t('sprint.improve') }}</Label>
        <textarea
          id="improve"
          v-model="improve"
          name="improve"
          class="w-full rounded-lg border border-line bg-white px-3 py-2 text-sm"
          rows="3"
        />
        <Label for="actions">{{ t('sprint.actions') }}</Label>
        <p class="text-sm text-muted">{{ t('sprint.actionsHint') }}</p>
        <textarea
          id="actions"
          v-model="actions"
          name="actions"
          class="w-full rounded-lg border border-line bg-white px-3 py-2 text-sm"
          rows="4"
        />
        <div class="flex gap-2">
          <Button type="button" @click="saveNotes">{{ t('sprint.save') }}</Button>
          <Button type="button" variant="ghost" @click="toTasks">{{ t('sprint.toTasks') }}</Button>
        </div>
      </form>
      <template v-if="asideRows.length" #aside>
        <dl class="space-y-3 py-3 text-sm">
          <div v-for="row in asideRows" :key="row.label">
            <dt class="text-muted">{{ row.label }}</dt>
            <dd>{{ row.value }}</dd>
          </div>
        </dl>
      </template>
    </DetailPage>
  </AsyncState>
  <Dialog :open="showClose" :title="t('sprint.closeTitle')" @close="showClose = false">
    <p class="text-sm text-muted" data-testid="sprint-close-lead">
      {{ openWork.length ? t('sprint.closeHint') : t('sprint.closeNothing') }}
    </p>
    <ul v-if="openWork.length" class="my-3 space-y-1 text-sm">
      <li v-for="item in openWork" :key="item.id">
        <span :title="item.requirementName || undefined">{{ itemLabel(item) }}</span>
      </li>
    </ul>
    <p v-if="waitingCount" data-testid="sprint-waiting" class="mb-3 text-sm">
      {{ t('sprint.waiting', { count: waitingCount }) }}
    </p>
    <label v-if="openWork.length" class="mb-2 flex items-center gap-2 text-sm">
      <input v-model="move" type="radio" name="move" value="next" />
      {{ nextMoveLabel() }}
    </label>
    <label v-if="openWork.length" class="mb-3 flex items-center gap-2 text-sm">
      <input v-model="move" type="radio" name="move" value="unscheduled" />
      {{ t('sprint.toBacklog') }}
    </label>
    <template #footer>
      <Button variant="ghost" type="button" @click="showClose = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="button" @click="close">{{ t('sprint.close') }}</Button>
    </template>
  </Dialog>
  <RequestReviewDialog
    :open="askOpen"
    :project="project"
    :version="sprint?.version ?? ''"
    :phase="askPhase"
    :rows="askRows"
    :can-manage="canManage"
    @close="askOpen = false"
    @created="asked"
  />
</template>
