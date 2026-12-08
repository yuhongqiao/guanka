<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import RequestReviewDialog from '@/components/RequestReviewDialog.vue'
import AsyncState from '@/components/AsyncState.vue'
import CountText from '@/components/CountText.vue'
import EmptyState from '@/components/EmptyState.vue'
import PhaseMark from '@/components/templates/PhaseMark.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Checkbox from '@/components/ui/checkbox.vue'
import Dialog from '@/components/ui/dialog.vue'
import SearchField from '@/components/SearchField.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { activityPhrase, type ActivityNote } from '@/lib/activity'
import { showDate, showWhen } from '@/lib/date'
import { canManageProject, plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { PHASES, canWork, projectWritable } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const { t, te, locale } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function healthDot(health: string) {
  if (health === 'red') return 'bg-danger'
  if (health === 'yellow') return 'bg-warning'
  if (health === 'green') return 'bg-success'
  return ''
}

function healthText(health: string) {
  const key = `projects.health_${health}`
  return te(key) ? String(t(key)) : health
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
const code = computed(() => String(route.params.project))
const version = computed(() => (typeof route.query.version === 'string' ? route.query.version : ''))
const stuck = computed(() => route.query.stuck === '1')
const gate = computed(() => (typeof route.query.gate === 'string' ? route.query.gate : ''))
const q = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const owner = computed(() => (typeof route.query.owner === 'string' ? route.query.owner : ''))
const error = ref<unknown>(null)
const showCreate = ref(false)
const showReview = ref(false)
const name = ref('')
const priority = ref('medium')
const bodyText = ref('')
const acceptance = ref('')
const joinMode = ref<'' | 'change' | 'new'>('')
const joinReason = ref('')
const freshPlace = ref('')

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: code.value } } })),
})
const {
  data: board,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    code.value,
    'board',
    { version: version.value, stuck: stuck.value },
  ]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/board', {
        params: {
          path: { project: code.value },
          query: {
            ...(version.value ? { version: version.value } : {}),
            ...(stuck.value ? { stuck: '1' } : {}),
          },
        },
      }),
    ),
})
const { data: activity } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'activity', { limit: 10 }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/activity', {
        params: { path: { project: code.value }, query: { limit: '10' } },
      }),
    ),
})
const { data: versionTasks } = useQuery({
  queryKey: computed(() => [
    'projects',
    code.value,
    'tasks',
    { requirement: 'none', version: board.value?.version?.code },
  ]),
  enabled: computed(() => showReview.value && Boolean(board.value?.version?.code)),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks', {
        params: {
          path: { project: code.value },
          query: {
            requirement: 'none',
            version: board.value?.version?.code ?? '',
            phase: board.value?.currentPhase ?? '',
            limit: '200',
          },
        },
      }),
    ),
})

const openVersionTasks = computed(() =>
  (versionTasks.value?.items ?? []).filter(
    (task) =>
      task.status !== 'pending_review' && task.status !== 'passed' && task.status !== 'cancelled',
  ),
)
function bugCount(severity: string) {
  return useQuery({
    queryKey: computed(() => ['projects', code.value, 'bugs', { open: '1', severity }]),
    queryFn: () =>
      call(
        api.GET('/api/projects/{project}/bugs', {
          params: {
            path: { project: code.value },
            query: { open: '1', severity, limit: '1' },
          },
        }),
      ),
  })
}
const severeOne = bugCount('1')
const severeTwo = bugCount('2')
const severe = computed(
  () => (severeOne.data.value?.total ?? 0) + (severeTwo.data.value?.total ?? 0),
)
const openTasks = computed(() => {
  const rows = (board.value?.requirements ?? []).reduce(
    (sum, row) => sum + Math.max(0, row.taskTotal - row.taskDone),
    0,
  )
  const version = Math.max(
    0,
    (board.value?.versionTaskTotal ?? 0) - (board.value?.versionTaskDone ?? 0),
  )
  return rows + version
})
const openBlockers = computed(() => board.value?.blockers?.length ?? 0)
const milestoneBlock = computed(() => board.value?.milestones)
const showMilestones = computed(() => {
  const value = milestoneBlock.value
  if (!value) return false
  return (value.overdue?.length ?? 0) > 0 || value.next != null
})
const extraDependencies = computed(() => {
  const linked = new Set(
    (board.value?.blockers ?? []).flatMap((item) => (item.dependencyId ? [item.dependencyId] : [])),
  )
  return (board.value?.dependencies ?? []).filter((item) => !linked.has(item.id)).length
})
const blockCount = computed(() => openBlockers.value + extraDependencies.value)
const passedRelease = computed(
  () =>
    (board.value?.requirements ?? []).filter(
      (row) => row.phases[PHASES.indexOf('release')] === 'passed',
    ).length,
)
const requirementTotal = computed(() => board.value?.requirements?.length ?? 0)
const stampPlay = ref(new Set<string>())
watch(board, (next, prev) => {
  if (!next || !prev) return
  const play = new Set<string>()
  for (const gate of next.gates) {
    const before = prev.gates.find((item) => item.phase === gate.phase)
    if (before && before.status !== 'passed' && gate.status === 'passed') {
      play.add(`gate:${gate.phase}`)
    }
  }
  for (const row of next.requirements) {
    const old = prev.requirements.find((item) => item.code === row.code)
    if (!old) continue
    row.phases.forEach((status, index) => {
      if (old.phases[index] !== 'passed' && status === 'passed') {
        play.add(`cell:${row.code}:${PHASES[index]}`)
      }
    })
  }
  stampPlay.value = play
})
const currentGate = computed(() =>
  board.value?.gates.find((item) => item.phase === board.value?.currentPhase),
)
const missingApprover = computed(
  () =>
    Boolean(board.value?.version) &&
    Boolean(board.value?.currentPhase) &&
    (currentGate.value?.approvers.length ?? 0) === 0,
)
const canManage = computed(() => canManageProject(projectInfo.value))
const owners = computed(() => {
  const seen = new Map<string, string>()
  for (const row of board.value?.requirements ?? []) {
    if (row.ownerId) seen.set(row.ownerId, row.ownerName || row.ownerId)
  }
  return [...seen.entries()].map(([id, name]) => ({ id, name }))
})
const visibleRows = computed(() => {
  const index = PHASES.indexOf(gate.value as (typeof PHASES)[number])
  const text = q.value.trim().toLowerCase()
  return (board.value?.requirements ?? []).filter((row) => {
    if (index >= 0 && (row.phases[index] === 'passed' || row.phases[index] === 'skipped'))
      return false
    if (owner.value && row.ownerId !== owner.value) return false
    if (!text) return true
    return row.code.toLowerCase().includes(text) || row.name.toLowerCase().includes(text)
  })
})

const gatePassed = computed(() => board.value?.version?.requirementPassed === true)
const freshVersions = computed(() =>
  (board.value?.versions ?? []).filter(
    (item) =>
      item.status !== 'closed' &&
      item.code !== board.value?.version?.code &&
      item.requirementPassed !== true,
  ),
)
const registerReady = computed(() => {
  if (name.value.trim() === '') return false
  if (!gatePassed.value) return true
  if (joinMode.value === 'change') return joinReason.value.trim() !== ''
  if (joinMode.value === 'new') return freshPlace.value !== ''
  return false
})

function resetJoin() {
  joinMode.value = ''
  joinReason.value = ''
  freshPlace.value = ''
}

watch(showCreate, (open) => {
  if (open) resetJoin()
})

function daysOpen(date: string) {
  const start = new Date(`${date}T00:00:00`)
  if (Number.isNaN(start.getTime())) return 0
  return Math.max(0, Math.floor((Date.now() - start.getTime()) / 86400000))
}

function dependencyStatus(status: string) {
  const known = ['waiting', 'received', 'developing', 'integrating', 'done', 'wont']
  return known.includes(status) ? t(`dependencies.statusValue.${status}`) : status
}

function versionOption(item: { code: string; status: string; phases: { plannedOn: string }[] }) {
  const dates = item.phases
    .map((phase) => phase.plannedOn)
    .filter(Boolean)
    .sort()
  const range = dates.length > 0 ? `${dates[0]} – ${dates[dates.length - 1]}` : ''
  const statusKey = `versions.${item.status}`
  const status = te(statusKey) ? String(t(statusKey)) : item.status
  return [item.code, status, range].filter(Boolean).join(' · ')
}

function overdue(date: string, status: string) {
  if (!date || status === 'passed' || status === 'skipped') return false
  return date < new Date().toISOString().slice(0, 10)
}

function phrase(action: string, label: string, note?: ActivityNote | null) {
  return activityPhrase(action, label, translate, te, note)
}

const projectStatusLabel = computed(() => {
  const status = projectInfo.value?.status
  if (status !== 'paused' && status !== 'closed') return ''
  const key = `projects.status_${status}`
  return te(key) ? String(t(key)) : status
})
const writable = computed(() => projectWritable(projectInfo.value?.status))
const canCreateVersion = computed(() => writable.value && projectInfo.value?.myRole === 'manager')
const reviewItems = computed(() => {
  const phase = board.value?.currentPhase
  if (!phase) return []
  const index = PHASES.indexOf(phase as (typeof PHASES)[number])
  return (board.value?.requirements ?? []).filter((row) => row.phases[index] === 'in_progress')
})
const reviewRows = computed(() =>
  reviewItems.value.map((row) => ({
    code: row.code,
    name: row.name,
    noAcceptance: row.noAcceptance === true,
    rejection: row.rejection,
  })),
)

function realBlocker(blocker: string | undefined) {
  const text = blocker?.trim() ?? ''
  return text !== '' && text !== '—'
}

function setVersion(next: string) {
  void router.replace({ query: { ...route.query, version: next || undefined } })
}

function setSearch(next: string) {
  void router.replace({ query: { ...route.query, q: next || undefined } })
}

function setOwner(next: string) {
  void router.replace({ query: { ...route.query, owner: next || undefined } })
}

function toggleStuck(event: Event) {
  const on = (event.target as HTMLInputElement).checked
  void router.replace({ query: { ...route.query, stuck: on ? '1' : undefined } })
}

function setGate(phase: string) {
  void router.replace({
    query: { ...route.query, gate: route.query.gate === phase ? undefined : phase },
  })
}

async function register() {
  if (!registerReady.value) return
  error.value = null
  const versionCode = board.value?.version?.code
  const placement: { version?: string; pool?: boolean; join?: string; reason?: string } = {}
  if (!gatePassed.value) {
    if (versionCode) placement.version = versionCode
  } else if (joinMode.value === 'change') {
    placement.version = versionCode
    placement.join = 'change'
    placement.reason = joinReason.value.trim()
  } else if (freshPlace.value === 'pool') {
    placement.pool = true
    placement.join = 'new'
  } else {
    placement.version = freshPlace.value
    placement.join = 'new'
  }
  try {
    const created = await call(
      api.POST('/api/projects/{project}/requirements', {
        params: { path: { project: code.value } },
        body: {
          name: name.value,
          priority: priority.value,
          ...placement,
          ...(bodyText.value ? { body: bodyText.value } : {}),
          ...(acceptance.value ? { acceptance: acceptance.value } : {}),
        },
      }),
    )
    showCreate.value = false
    name.value = ''
    bodyText.value = ''
    acceptance.value = ''
    resetJoin()
    succeeded(translate('done.registered', { code: created.code }))
    await invalidateProject(code.value)
    await router.push(`/projects/${code.value}/requirements/${created.code}`)
  } catch (err) {
    error.value = err
  }
}

async function asked(id: string) {
  showReview.value = false
  succeeded(translate('requirement.asked'))
  await invalidateProject(code.value)
  await router.push(`/projects/${code.value}/reviews/${id}`)
}
</script>

<template>
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <WorkbenchPage :title="projectInfo?.name || code">
      <template v-if="projectStatusLabel" #title-extra>
        <span class="text-sm font-normal text-muted" data-testid="project-status">{{
          projectStatusLabel
        }}</span>
      </template>
      <template v-if="board?.version && projectInfo?.health" #subtitle>
        <p class="mt-1 flex flex-wrap items-center gap-2 text-sm" data-testid="board-health">
          <span
            class="inline-block h-2.5 w-2.5 rounded-full"
            :class="healthDot(projectInfo.health)"
          />
          <span class="text-muted">{{ t('projects.health') }}</span>
          {{ healthText(projectInfo.health) }}
          <span
            v-if="projectInfo.health === 'red' || projectInfo.health === 'yellow'"
            data-testid="board-health-reasons"
            >{{ reasonText(projectInfo.healthReasons) }}</span
          >
        </p>
      </template>
      <template v-if="board?.version" #actions>
        <label class="flex items-center gap-2 text-sm text-muted">
          <span class="shrink-0">{{ t('board.switchVersion') }}</span>
          <Select :model-value="board?.version?.code ?? ''" @update:model-value="setVersion">
            <option v-for="item in board?.versions ?? []" :key="item.id" :value="item.code">
              {{ versionOption(item) }}
            </option>
          </Select>
        </label>
        <Button
          v-if="writable && canWork(projectInfo?.myRole)"
          variant="ghost"
          @click="showReview = true"
        >
          {{ t('board.request') }}
        </Button>
        <Button v-if="writable && canWork(projectInfo?.myRole)" @click="showCreate = true">{{
          t('board.register')
        }}</Button>
      </template>
      <template v-if="board?.version" #metrics>
        <RouterLink class="metric" :to="`/projects/${code}/requirements`">
          <span class="metric-label">{{ t('board.progress') }}</span>
          <span class="metric-value"
            ><CountText :value="passedRelease" />/<CountText :value="requirementTotal"
          /></span>
        </RouterLink>
        <button type="button" class="metric" @click="currentGate && setGate(currentGate.phase)">
          <span class="metric-label">{{ t('board.phaseNow') }}</span>
          <span class="metric-value text-base">
            {{ currentGate ? t(`phase.${currentGate.phase}`) : t('states.none') }}
          </span>
        </button>
        <RouterLink
          class="metric"
          :to="{ path: `/projects/${code}/reviews`, query: { mine: '1' } }"
        >
          <span class="metric-label">{{ t('board.pending') }}</span>
          <span class="metric-value"><CountText :value="board.pendingMine ?? 0" /></span>
        </RouterLink>
        <RouterLink class="metric" :to="`/projects/${code}/tasks`">
          <span class="metric-label">{{ t('board.openTasks') }}</span>
          <span class="metric-value"><CountText :value="openTasks" /></span>
        </RouterLink>
        <RouterLink class="metric" :to="{ path: `/projects/${code}/bugs`, query: { open: '1' } }">
          <span class="metric-label">{{ t('board.severe') }}</span>
          <span class="metric-value"><CountText :value="severe" /></span>
        </RouterLink>
        <RouterLink
          class="metric"
          :to="{ path: `/projects/${code}/dependencies`, query: { open: '1' } }"
        >
          <span class="metric-label">{{ t('board.blocks') }}</span>
          <span class="metric-value"><CountText :value="blockCount" /></span>
          <span class="metric-note">{{
            t('board.blockNote', { blockers: openBlockers, dependencies: extraDependencies })
          }}</span>
        </RouterLink>
      </template>
      <EmptyState v-if="!board?.version">
        <template v-if="writable">
          <p class="text-base font-medium">{{ t('board.createVersion') }}</p>
          <p>{{ t('board.noVersion') }}</p>
          <RouterLink
            v-if="canCreateVersion"
            class="go-person"
            :to="`/projects/${code}/versions?create=1`"
            >{{ t('versions.create') }}</RouterLink
          >
          <p v-else>{{ t('board.askManager') }}</p>
        </template>
        <p v-else>{{ t('board.noVersion') }}</p>
      </EmptyState>
      <template v-else>
        <p v-if="missingApprover" class="mb-3 text-sm text-warning">
          {{ t('board.noApprover') }}
          <RouterLink :to="`/projects/${code}/settings?tab=phases`">{{
            t('board.configure')
          }}</RouterLink>
        </p>
        <ol class="steps mb-4">
          <li v-for="item in board.gates" :key="item.phase">
            <button
              type="button"
              class="step"
              :class="{ 'step-on': item.phase === board.currentPhase || item.phase === gate }"
              :data-testid="`gate-${item.phase}`"
              @click="setGate(item.phase)"
            >
              <StatusMark
                :status="item.status"
                :label="t(`phase.${item.phase}`)"
                stamp
                :play="stampPlay.has(`gate:${item.phase}`)"
              />
              <p class="mt-1 text-xs text-muted">
                <span v-if="item.passedOn">{{
                  t('board.passedOn', { date: showDate(item.passedOn) })
                }}</span>
                <span
                  v-else-if="item.plannedOn"
                  :class="{ 'text-danger': overdue(item.plannedOn, item.status) }"
                >
                  {{ t('board.plan', { date: item.plannedOn }) }}
                </span>
              </p>
              <p class="text-xs text-muted">
                {{ t('board.passedCount', { done: item.passed ?? 0, total: item.total ?? 0 }) }}
              </p>
              <p
                v-if="item.status === 'passed' && (item.appended ?? 0) > 0"
                class="text-xs text-muted"
                :data-testid="`gate-appended-${item.phase}`"
              >
                {{ t('scope.appendedCount', { count: item.appended }) }}
              </p>
            </button>
          </li>
        </ol>
        <div class="filter-bar mb-3 flex flex-wrap items-center gap-3">
          <h2 class="text-base font-semibold">{{ t('board.matrix') }}</h2>
          <SearchField
            class="max-w-56"
            :model-value="q"
            :label="t('board.search')"
            name="board-q"
            @search="setSearch"
          />
          <Select
            :model-value="owner"
            name="owner"
            :aria-label="t('board.owner')"
            @update:model-value="setOwner"
          >
            <option value="">{{ t('board.allOwner') }}</option>
            <option v-for="item in owners" :key="item.id" :value="item.id">{{ item.name }}</option>
          </Select>
          <label class="flex items-center gap-2 text-sm">
            <Checkbox :checked="stuck" @change="toggleStuck" />
            {{ t('board.stuck') }}
          </label>
        </div>
        <EmptyState v-if="board.requirements.length === 0">
          <p>{{ writable ? t('board.firstRequirement') : t('board.emptyRequirements') }}</p>
          <Button v-if="writable && canWork(projectInfo?.myRole)" @click="showCreate = true">{{
            t('board.register')
          }}</Button>
        </EmptyState>
        <div v-else class="overflow-x-auto rounded-lg border border-line bg-white">
          <table class="board-matrix w-full text-sm">
            <colgroup>
              <col class="board-col-code" />
              <col class="board-col-name" />
              <col class="board-col-owner" />
              <col v-for="phase in PHASES" :key="phase" class="board-col-phase" />
              <col class="board-col-tasks" />
              <col class="board-col-blocker" />
            </colgroup>
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('board.requirement') }}</th>
                <th class="p-2">{{ t('board.name') }}</th>
                <th class="p-2">{{ t('board.owner') }}</th>
                <th
                  v-for="phase in PHASES"
                  :key="phase"
                  class="board-phase p-2"
                  :title="t(`phase.${phase}`)"
                  :aria-label="t(`phase.${phase}`)"
                >
                  {{ t(`phaseShort.${phase}`) }}
                </th>
                <th class="p-2">{{ t('board.tasks') }}</th>
                <th class="p-2">{{ t('board.blocker') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="visibleRows.length === 0">
                <td class="p-3 text-muted" :colspan="PHASES.length + 4">
                  {{ t('board.noMatch') }}
                </td>
              </tr>
              <tr v-for="row in visibleRows" :key="row.code" class="border-b">
                <td class="p-2 whitespace-nowrap">
                  <RouterLink :to="`/projects/${code}/requirements/${row.code}`">{{
                    row.code
                  }}</RouterLink>
                  <span
                    v-if="row.appended"
                    class="ml-1 text-xs text-muted"
                    :title="row.appendReason || t('scope.appended')"
                    data-testid="appended-mark"
                    >{{ t('scope.appended') }}</span
                  >
                </td>
                <td class="p-2">
                  <span
                    class="cell-clip board-name-clip"
                    data-testid="matrix-name"
                    :title="row.name"
                    >{{ row.name }}</span
                  >
                </td>
                <td class="p-2">
                  <span
                    class="cell-clip"
                    data-testid="matrix-owner"
                    :title="row.ownerName || t('states.none')"
                    >{{ row.ownerName || t('states.none') }}</span
                  >
                </td>
                <td
                  v-for="(status, index) in row.phases"
                  :key="PHASES[index]"
                  class="board-phase p-2 text-center"
                  :data-testid="`cell-${row.code}-${PHASES[index]}`"
                >
                  <PhaseMark
                    :status="status"
                    :label="t(`phase.${PHASES[index]}`)"
                    stamp
                    :play="stampPlay.has(`cell:${row.code}:${PHASES[index]}`)"
                  />
                </td>
                <td class="p-2">
                  <span
                    class="inline-block h-1.5 w-10 overflow-hidden rounded bg-canvas align-middle"
                  >
                    <span
                      class="bar-fill block h-full bg-primary"
                      :style="{
                        width: row.taskTotal ? `${(row.taskDone / row.taskTotal) * 100}%` : '0%',
                      }"
                    />
                  </span>
                  {{ row.taskDone }}/{{ row.taskTotal }}
                </td>
                <td class="p-2">
                  <div class="flex min-w-0 items-baseline gap-2">
                    <span
                      v-if="realBlocker(row.blocker)"
                      class="cell-clip"
                      data-testid="matrix-blocker"
                      :title="row.blocker"
                      >{{ row.blocker }}</span
                    >
                    <RouterLink
                      v-if="row.rejection"
                      class="cell-clip shrink-0 text-danger"
                      data-testid="rejection-link"
                      :to="`/projects/${code}/reviews/${row.rejection.reviewId}`"
                      :title="(row.rejection.comments ?? []).join('\n')"
                      >{{
                        t('board.rejected', { phase: t(`phase.${row.rejection.phase}`) })
                      }}</RouterLink
                    >
                    <span
                      v-if="!realBlocker(row.blocker) && !row.rejection"
                      class="cell-clip"
                      data-testid="matrix-blocker"
                      :title="row.blocker || t('states.none')"
                      >{{ row.blocker || t('states.none') }}</span
                    >
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-if="board?.version" #aside>
        <section
          v-if="showMilestones && milestoneBlock"
          class="rounded-lg border border-line bg-white p-5"
          data-testid="board-milestones"
        >
          <h2 class="text-base font-semibold">{{ t('board.milestones') }}</h2>
          <ul class="mt-3 space-y-2 text-sm">
            <li v-for="item in milestoneBlock.overdue" :key="item.id" class="text-danger">
              {{ item.code }} {{ item.name }} {{ t('board.overdueDays', { count: item.days }) }}
            </li>
            <li v-if="milestoneBlock.next">
              {{ milestoneBlock.next.code }} {{ milestoneBlock.next.name }}
              {{ milestoneBlock.next.date }}
              {{ t('board.daysLeft', { count: milestoneBlock.next.days }) }}
              {{
                t('board.linkedDone', {
                  done: milestoneBlock.next.done,
                  total: milestoneBlock.next.linked,
                })
              }}
            </li>
          </ul>
          <RouterLink
            class="mt-3 inline-block text-sm underline"
            :to="`/projects/${code}/plan?version=${board.version.code}`"
            >{{ t('board.viewPlan') }}</RouterLink
          >
        </section>
        <section class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">{{ t('board.blockers') }}</h2>
          <p v-if="board.blockers.length === 0" class="mt-2 text-sm text-muted">
            {{ t('board.emptyBlockers') }}
          </p>
          <ul v-else class="mt-3 space-y-2 text-sm">
            <li v-for="item in board.blockers" :key="item.id">
              <RouterLink data-testid="blocker-link" :to="`/projects/${code}/blockers`">
                {{ item.summary }} · {{ item.waitingOn }} ·
                {{ t('board.days', { count: daysOpen(item.startedOn) }) }}
              </RouterLink>
            </li>
          </ul>
        </section>
        <section class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">{{ t('board.dependencies') }}</h2>
          <p v-if="(board.dependencies ?? []).length === 0" class="mt-2 text-sm text-muted">
            {{ t('board.emptyDependencies') }}
          </p>
          <ul v-else class="mt-3 space-y-2 text-sm">
            <li v-for="item in board.dependencies" :key="item.id">
              <RouterLink
                :class="{ 'text-danger': item.overdue }"
                :to="`/projects/${code}/dependencies/${item.id}`"
              >
                {{ item.name }} · {{ item.party }} · {{ dependencyStatus(item.status) }}
                <span v-if="item.overdue" class="text-danger" data-testid="dep-overdue">
                  · {{ t('dependencies.overdue', { count: item.overdueDays }) }}
                </span>
              </RouterLink>
            </li>
          </ul>
        </section>
        <section v-if="board.repoBound" class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">
            <RouterLink :to="`/projects/${code}/docs`">{{
              t('board.lint', { count: board.lintOpen })
            }}</RouterLink>
          </h2>
        </section>
        <section class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">{{ t('activity.title') }}</h2>
          <ul class="mt-3 space-y-2 text-sm">
            <li
              v-for="item in activity?.items ?? []"
              :key="item.id"
              class="flex items-baseline gap-2"
            >
              <ActorName
                class="shrink-0 font-medium"
                :name="item.actorName"
                :kind="item.actorKind"
                :owner="item.ownerName"
              />
              <span
                class="min-w-0 flex-1 truncate text-muted"
                :title="phrase(item.action, item.label, item.note)"
                >{{ phrase(item.action, item.label, item.note) }}</span
              >
              <time class="shrink-0 text-xs text-faint">{{
                showWhen(item.createdAt, new Date(), t('time.yesterday'))
              }}</time>
            </li>
            <li v-if="!activity?.items.length" class="text-muted">{{ t('activity.empty') }}</li>
          </ul>
        </section>
      </template>
    </WorkbenchPage>
  </AsyncState>
  <Dialog :open="showCreate" :title="t('board.register')" @close="showCreate = false">
    <form id="register-requirement" class="space-y-3" @submit.prevent="register">
      <Label for="req-name">{{ t('board.name') }}</Label>
      <Input id="req-name" v-model="name" required />
      <Label for="req-priority">{{ t('priority.label') }}</Label>
      <Select id="req-priority" v-model="priority">
        <option value="low">{{ t('priority.low') }}</option>
        <option value="medium">{{ t('priority.medium') }}</option>
        <option value="high">{{ t('priority.high') }}</option>
      </Select>
      <Label for="board-body">{{ t('requirement.body') }}</Label>
      <Textarea id="board-body" v-model="bodyText" rows="4" />
      <Label for="board-acceptance">{{ t('requirement.acceptance') }}</Label>
      <Textarea id="board-acceptance" v-model="acceptance" rows="3" />
      <fieldset v-if="gatePassed" data-testid="join-choice" class="space-y-2 text-sm">
        <legend>{{ t('scope.join') }}</legend>
        <label class="flex items-center gap-2">
          <input v-model="joinMode" type="radio" name="join-mode" value="change" />
          {{ t('scope.change') }}
        </label>
        <label class="flex items-center gap-2">
          <input v-model="joinMode" type="radio" name="join-mode" value="new" />
          {{ t('scope.fresh') }}
        </label>
      </fieldset>
      <template v-if="gatePassed && joinMode === 'change'">
        <Label for="join-reason">{{ t('scope.reason') }}</Label>
        <Textarea id="join-reason" v-model="joinReason" rows="2" />
      </template>
      <template v-if="gatePassed && joinMode === 'new'">
        <Label for="fresh-place">{{ t('scope.place') }}</Label>
        <Select id="fresh-place" v-model="freshPlace">
          <option value="">{{ t('scope.choose') }}</option>
          <option value="pool">{{ t('scope.pool') }}</option>
          <option v-for="item in freshVersions" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
      </template>
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="register-requirement" :disabled="!registerReady">{{
        t('board.register')
      }}</Button>
    </template>
  </Dialog>
  <RequestReviewDialog
    :open="showReview"
    :project="code"
    :version="board?.version?.code ?? ''"
    :phase="board?.currentPhase ?? ''"
    :rows="reviewRows"
    :no-approver="missingApprover"
    :can-manage="canManage"
    @close="showReview = false"
    @created="asked"
  >
    <template v-if="openVersionTasks.length">
      <p class="text-sm">{{ t('board.versionTasks') }}</p>
      <ul class="text-sm">
        <li v-for="task in openVersionTasks" :key="task.id">{{ task.ref }} {{ task.name }}</li>
      </ul>
    </template>
  </RequestReviewDialog>
</template>
