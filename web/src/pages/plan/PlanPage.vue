<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import AsyncState from '@/components/AsyncState.vue'
import TaskImportDialog from '@/components/TaskImportDialog.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { X } from '@lucide/vue'
import { planDay } from '@/lib/date'
import { confirm } from '@/lib/confirm'
import { plainError } from '@/lib/errors'
import { showWhen } from '@/lib/date'
import { succeeded } from '@/lib/toast'
import WbsGantt from './WbsGantt.vue'
import { dateOffset, defaultScale, padRange, todayFraction, type Scale } from './timeline'

type PlanTask = components['schemas']['PlanTask']
type Milestone = components['schemas']['MilestoneView']
type Pred = { ref: string; kind: 'FS' | 'SS' }

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const formError = ref<unknown>(null)
const hint = ref('')
const showImport = ref(false)
const showLines = ref(false)
const newLine = ref('')
const names = reactive<Record<string, string>>({})
const editing = ref<PlanTask | null>(null)
const savedNotices = ref<string[] | null>(null)
const draft = reactive({ lineId: '', place: 'keep', startsOn: '', dueOn: '', preds: [] as Pred[] })
const milestoneOpen = ref(false)
const current = ref<Milestone | null>(null)
const milestone = reactive({
  name: '',
  date: '',
  loadedDate: '',
  ownerId: '',
  criteria: '',
  tasks: [] as string[],
  reason: '',
  reachDate: '',
  reachNote: '',
  undoReason: '',
})
const scaleChoice = ref<Scale | null>(null)

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

const versionQuery = computed(() => queryText(route.query.version))

function setQuery(patch: Record<string, string | undefined>) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  void router.replace({ query: next })
}

const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', {
        params: { path: { project: project.value } },
      }),
    ),
})
const {
  data: plan,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'plan', versionQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/plan', {
        params: {
          path: { project: project.value },
          query: { version: versionQuery.value || undefined },
        },
      }),
    ),
})

watch(
  versions,
  (value) => {
    if (versionQuery.value || !value?.items.length) return
    const open = value.items.find((item) => item.status !== 'closed')
    if (open) setQuery({ version: open.code })
  },
  { immediate: true },
)

const isEmpty = computed(() => {
  const value = plan.value
  if (!value) return false
  return value.lines.length === 0 && value.milestones.length === 0 && value.tasks.length === 0
})
const axis = computed(() => {
  const value = plan.value
  if (!value) return null
  const dates = [
    ...value.tasks.flatMap((task) => [task.startsOn, task.dueOn].filter((date) => date != null)),
    ...value.milestones.map((item) => item.date),
  ]
  return padRange(dates)
})
const scale = computed<Scale>(
  () => scaleChoice.value ?? (axis.value ? defaultScale(axis.value.days) : 'day'),
)
const nextMilestone = computed(() =>
  (plan.value?.milestones ?? [])
    .filter((item) => !item.reachedOn && item.overdueDays === 0)
    .slice()
    .sort((left, right) => left.date.localeCompare(right.date))
    .at(0),
)
const lineChanged = computed(() => draft.lineId !== (editing.value?.lineId ?? ''))
const siblings = computed(() =>
  (plan.value?.tasks ?? []).filter(
    (task) => task.lineId === draft.lineId && task.id !== editing.value?.id,
  ),
)
const predChoices = computed(() =>
  (plan.value?.tasks ?? []).filter((task) => task.id !== editing.value?.id),
)
const notices = computed(() => {
  if (savedNotices.value) return savedNotices.value
  const task = editing.value
  if (!task) return []
  return [...task.conflicts, ...task.unfinished]
})
const dateChanged = computed(() => current.value != null && milestone.date !== milestone.loadedDate)
const needsReachNote = computed(
  () =>
    current.value != null && current.value.linked > 0 && current.value.done < current.value.linked,
)

function allows(action: string) {
  return plan.value?.allowedActions.includes(action) ?? false
}

function daysLeft(date: string) {
  const today = plan.value?.today
  if (!today) return 0
  return Math.max(dateOffset(today, date) ?? 0, 0)
}

function mark(start?: string, end?: string) {
  return todayFraction(start, end, plan.value?.today ?? '')
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

function openEdit(task: PlanTask) {
  editing.value = task
  draft.lineId = task.lineId ?? ''
  draft.place = 'keep'
  draft.startsOn = task.startsOn ?? ''
  draft.dueOn = task.dueOn ?? ''
  draft.preds = task.predecessors.map((link) => ({
    ref: link.wbs || link.ref,
    kind: link.kind?.toUpperCase() === 'SS' ? 'SS' : 'FS',
  }))
  savedNotices.value = null
  formError.value = null
  hint.value = ''
}

function addPred() {
  draft.preds.push({ ref: '', kind: 'FS' })
}

function removePredName(ref: string) {
  return ref ? t('plan.removePredOf', { label: ref }) : t('plan.removePredRow')
}

async function savePlan() {
  const task = editing.value
  if (!task) return
  formError.value = null
  const body: components['schemas']['TaskPatchBody'] = {
    predecessors: draft.preds.filter((item) => item.ref).map((item) => `${item.ref} ${item.kind}`),
  }
  if (!draft.lineId) body.clearLine = true
  else {
    body.line = plan.value?.lines.find((line) => line.id === draft.lineId)?.name ?? ''
    if (draft.place === 'first') body.first = true
    else if (draft.place.startsWith('after:')) body.after = draft.place.slice('after:'.length)
  }
  if (draft.startsOn) body.startsOn = draft.startsOn
  else body.clearStart = true
  if (draft.dueOn) body.dueOn = draft.dueOn
  else body.clearDue = true
  try {
    const saved = await call(
      api.PATCH('/api/projects/{project}/tasks/{taskId}', {
        params: { path: { project: project.value, taskId: task.id } },
        body,
      }),
    )
    savedNotices.value = [...(saved.conflicts ?? []), ...(saved.unfinished ?? [])]
    succeeded(translate('plan.saved'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

function openLines() {
  for (const line of plan.value?.lines ?? []) names[line.id] = line.name
  newLine.value = ''
  formError.value = null
  showLines.value = true
}

async function renameLine(id: string) {
  formError.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/plan-lines/{lineId}', {
        params: { path: { project: project.value, lineId: id } },
        body: { name: names[id] ?? '' },
      }),
    )
    succeeded(translate('plan.lineSaved'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function moveLine(index: number, dir: -1 | 1) {
  const lines = plan.value?.lines ?? []
  const target = index + dir
  if (target < 0 || target >= lines.length) return
  const body: components['schemas']['PlanLinePatchBody'] =
    dir < 0 && target === 0 ? { first: true } : { after: lines[dir < 0 ? target - 1 : target]?.id }
  formError.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/plan-lines/{lineId}', {
        params: { path: { project: project.value, lineId: lines[index]?.id ?? '' } },
        body,
      }),
    )
    succeeded(translate('plan.lineSaved'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function createLine() {
  formError.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/plan-lines', {
        params: { path: { project: project.value } },
        body: { version: plan.value?.version || versionQuery.value, name: newLine.value },
      }),
    )
    newLine.value = ''
    succeeded(translate('plan.lineCreated'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function removeLine(id: string, name: string) {
  const count = (plan.value?.tasks ?? []).filter((task) => task.lineId === id).length
  const ok = await confirm({
    title: translate('plan.deleteLineTitle', { name }),
    body: translate('plan.deleteLineBody', { count }),
    action: translate('plan.deleteLine'),
    danger: true,
  })
  if (!ok) return
  formError.value = null
  try {
    await call(
      api.DELETE('/api/projects/{project}/plan-lines/{lineId}', {
        params: { path: { project: project.value, lineId: id } },
      }),
    )
    succeeded(translate('plan.lineDeleted'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

function openMilestone(item: Milestone | null) {
  current.value = item
  milestone.name = item?.name ?? ''
  milestone.date = item?.date ?? plan.value?.today ?? ''
  milestone.loadedDate = item?.date ?? ''
  milestone.ownerId = item?.ownerId ?? ''
  milestone.criteria = item?.criteria ?? ''
  milestone.tasks = (item?.tasks ?? []).map((task) => task.wbs || task.ref)
  milestone.reason = ''
  milestone.reachDate = plan.value?.today ?? ''
  milestone.reachNote = ''
  milestone.undoReason = ''
  formError.value = null
  hint.value = ''
  milestoneOpen.value = true
}

function toggleLinked(token: string) {
  milestone.tasks = milestone.tasks.includes(token)
    ? milestone.tasks.filter((item) => item !== token)
    : [...milestone.tasks, token]
}

function milestoneBody() {
  return {
    name: milestone.name,
    date: milestone.date,
    ownerId: milestone.ownerId,
    criteria: milestone.criteria,
    tasks: milestone.tasks,
    reason: dateChanged.value ? milestone.reason : undefined,
    rowVersion: current.value?.rowVersion ?? 0,
  }
}

async function saveMilestone() {
  hint.value = ''
  formError.value = null
  if (!milestone.name.trim() || !milestone.date) return
  if (dateChanged.value && !milestone.reason.trim()) {
    hint.value = translate('plan.reasonRequired')
    return
  }
  try {
    if (!current.value) {
      current.value = await call(
        api.POST('/api/projects/{project}/milestones', {
          params: { path: { project: project.value } },
          body: {
            version: plan.value?.version || versionQuery.value,
            name: milestone.name,
            date: milestone.date,
            ownerId: milestone.ownerId || undefined,
            criteria: milestone.criteria || undefined,
            tasks: milestone.tasks,
          },
        }),
      )
      milestone.loadedDate = current.value.date
      succeeded(translate('plan.milestoneCreated'))
    } else {
      current.value = await call(
        api.PATCH('/api/projects/{project}/milestones/{milestoneId}', {
          params: { path: { project: project.value, milestoneId: current.value.id } },
          body: milestoneBody(),
        }),
      )
      milestone.loadedDate = current.value.date
      succeeded(translate('plan.milestoneSaved'))
    }
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function reachMilestone() {
  const item = current.value
  if (!item) return
  hint.value = ''
  formError.value = null
  if (needsReachNote.value && !milestone.reachNote.trim()) {
    hint.value = translate('plan.reachNoteRequired')
    return
  }
  try {
    current.value = await call(
      api.POST('/api/projects/{project}/milestones/{milestoneId}/reach', {
        params: { path: { project: project.value, milestoneId: item.id } },
        body: {
          date: milestone.reachDate || undefined,
          note: milestone.reachNote || undefined,
          rowVersion: item.rowVersion,
        },
      }),
    )
    succeeded(translate('plan.milestoneReached'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function undoReach() {
  const item = current.value
  if (!item) return
  hint.value = ''
  formError.value = null
  if (!milestone.undoReason.trim()) {
    hint.value = translate('plan.undoRequired')
    return
  }
  try {
    current.value = await call(
      api.POST('/api/projects/{project}/milestones/{milestoneId}/unreach', {
        params: { path: { project: project.value, milestoneId: item.id } },
        body: { reason: milestone.undoReason, rowVersion: item.rowVersion },
      }),
    )
    succeeded(translate('plan.milestoneUndone'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function removeMilestone() {
  const item = current.value
  if (!item) return
  const ok = await confirm({
    title: translate('plan.deleteMilestoneTitle', { name: `${item.code} ${item.name}` }),
    body: translate('plan.deleteMilestoneBody'),
    action: translate('plan.deleteMilestone'),
    danger: true,
  })
  if (!ok) return
  formError.value = null
  try {
    await call(
      api.DELETE('/api/projects/{project}/milestones/{milestoneId}', {
        params: { path: { project: project.value, milestoneId: item.id } },
      }),
    )
    milestoneOpen.value = false
    succeeded(translate('plan.milestoneDeleted'))
    await refresh()
  } catch (err) {
    formError.value = err
  }
}

async function download() {
  error.value = null
  try {
    const file = await call(
      api.GET('/api/projects/{project}/plan-export', {
        params: {
          path: { project: project.value },
          query: { version: plan.value?.version || versionQuery.value || undefined },
        },
      }),
    )
    const blob = new Blob([file.body], { type: 'text/csv;charset=utf-8' })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = file.filename
    link.click()
    URL.revokeObjectURL(link.href)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('plan.title')">
    <template #actions>
      <label class="plan-version flex items-center gap-2 text-sm text-muted">
        <span class="shrink-0">{{ t('plan.version') }}</span>
        <Select
          id="plan-version"
          :model-value="versionQuery"
          @update:model-value="setQuery({ version: $event })"
        >
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
      </label>
      <Button v-if="allows('edit')" @click="showImport = true">{{ t('plan.importWbs') }}</Button>
      <Button v-if="allows('edit')" variant="ghost" @click="openMilestone(null)">{{
        t('plan.newMilestone')
      }}</Button>
      <Button v-if="allows('edit') || allows('manage')" variant="ghost" @click="openLines">{{
        t('plan.manageLines')
      }}</Button>
      <Button v-if="plan" variant="ghost" @click="download">{{ t('plan.exportCsv') }}</Button>
    </template>
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" :empty="isEmpty" @retry="refetch()">
      <template #empty>
        <p>{{ allows('edit') ? t('plan.empty') : t('plan.emptyQuiet') }}</p>
        <div v-if="allows('edit')" class="flex gap-2">
          <Button @click="showImport = true">{{ t('plan.importWbs') }}</Button>
          <Button variant="ghost" @click="openLines">{{ t('plan.newLine') }}</Button>
        </div>
      </template>
      <section v-if="plan" class="space-y-6">
        <section>
          <h2 class="text-base font-semibold">{{ t('plan.milestones') }}</h2>
          <ul class="mt-3 flex gap-3 overflow-x-auto">
            <li v-for="item in plan.milestones" :key="item.id">
              <button
                type="button"
                class="plan-card"
                :class="{
                  'is-next': item.id === nextMilestone?.id,
                  'text-danger': !item.reachedOn && item.overdueDays > 0,
                }"
                @click="openMilestone(item)"
              >
                <span class="block font-medium">
                  <span v-if="item.reachedOn">✓ </span>{{ item.code }} {{ planDay(item.date) }}
                  {{ item.name }}
                </span>
                <span v-if="item.reachedOn" class="text-sm text-muted">{{
                  t('plan.reached')
                }}</span>
                <span v-else-if="item.overdueDays > 0" class="text-sm">{{
                  t('plan.overdueDays', { count: item.overdueDays })
                }}</span>
                <span v-else-if="item.id === nextMilestone?.id" class="text-sm">
                  {{ t('plan.daysLeft', { count: daysLeft(item.date) }) }}
                  {{ t('plan.linkedDone', { done: item.done, total: item.linked }) }}
                </span>
              </button>
            </li>
          </ul>
        </section>
        <section>
          <h2 class="text-base font-semibold">{{ t('plan.lines') }}</h2>
          <ul class="mt-3 space-y-2 text-sm">
            <li class="flex flex-wrap items-center gap-3">
              <i class="plan-swatch" style="background: var(--color-primary)" />
              <span>{{ t('plan.total') }}</span>
              <span>{{
                t('plan.doneCount', { done: plan.progress.done, total: plan.progress.total })
              }}</span>
              <span class="plan-meter">
                <span class="plan-meter-fill" :style="{ width: `${plan.progress.percent}%` }" />
                <i
                  v-if="mark(plan.progress.start, plan.progress.end) != null"
                  class="plan-meter-today"
                  :style="{ left: `${mark(plan.progress.start, plan.progress.end)}%` }"
                  :aria-label="t('plan.todayShould')"
                />
              </span>
              <span v-if="plan.progress.overdue > 0" class="text-danger">{{
                t('plan.overdueItems', { count: plan.progress.overdue })
              }}</span>
              <span v-if="plan.progress.start && plan.progress.end" class="text-muted">{{
                t('plan.range', {
                  start: planDay(plan.progress.start),
                  end: planDay(plan.progress.end),
                })
              }}</span>
            </li>
            <li v-for="line in plan.lines" :key="line.id" class="flex flex-wrap items-center gap-3">
              <i
                class="plan-swatch"
                :style="{ background: `var(--plan-${(((line.color % 8) + 8) % 8) + 1})` }"
              />
              <span>{{ line.name }}</span>
              <span>{{
                t('plan.doneCount', { done: line.progress.done, total: line.progress.total })
              }}</span>
              <span class="plan-meter">
                <span
                  class="plan-meter-fill"
                  :style="{
                    width: `${line.progress.percent}%`,
                    background: `var(--plan-${(((line.color % 8) + 8) % 8) + 1})`,
                  }"
                />
                <i
                  v-if="mark(line.progress.start, line.progress.end) != null"
                  class="plan-meter-today"
                  :style="{ left: `${mark(line.progress.start, line.progress.end)}%` }"
                  :aria-label="t('plan.todayShould')"
                />
              </span>
              <span v-if="line.progress.overdue > 0" class="text-danger">{{
                t('plan.overdueItems', { count: line.progress.overdue })
              }}</span>
              <span v-if="line.progress.start && line.progress.end" class="text-muted">{{
                t('plan.range', {
                  start: planDay(line.progress.start),
                  end: planDay(line.progress.end),
                })
              }}</span>
            </li>
          </ul>
        </section>
        <WbsGantt
          :project="project"
          :tasks="plan.tasks"
          :lines="plan.lines"
          :milestones="plan.milestones"
          :today="plan.today"
          :scale="scale"
          :version="plan.version"
          :can-edit="allows('edit')"
          @edit="openEdit"
          @update:scale="scaleChoice = $event"
        />
        <p v-if="plan.unscheduled > 0">
          <RouterLink :to="`/projects/${project}/tasks?version=${plan.version}`">{{
            t('plan.unscheduled', { count: plan.unscheduled })
          }}</RouterLink>
        </p>
      </section>
    </AsyncState>
  </ListPage>

  <Sheet
    :open="editing != null"
    :title="
      editing
        ? t('plan.editPlanOf', { label: editing.wbs || editing.code, name: editing.name })
        : t('plan.editPlan')
    "
    @close="editing = null"
  >
    <p v-if="notices.length" class="text-sm text-warning" data-testid="plan-saved-conflict">
      <span v-for="line in notices" :key="line" class="block">{{ line }}</span>
    </p>
    <form id="edit-plan" class="grid gap-3" @submit.prevent="savePlan">
      <Alert v-if="formError">{{ plainError(translate, formError) }}</Alert>
      <Label for="plan-line">{{ t('plan.line') }}</Label>
      <Select id="plan-line" v-model="draft.lineId" @update:model-value="draft.place = 'keep'">
        <option value="">{{ t('plan.unassigned') }}</option>
        <option v-for="line in plan?.lines ?? []" :key="line.id" :value="line.id">
          {{ line.name }}
        </option>
      </Select>
      <template v-if="draft.lineId">
        <Label for="plan-place">{{ t('plan.place') }}</Label>
        <Select id="plan-place" v-model="draft.place">
          <option value="keep">
            {{ lineChanged ? t('plan.placeLast') : t('plan.placeKeep') }}
          </option>
          <option value="first">{{ t('plan.placeFirst') }}</option>
          <option v-for="task in siblings" :key="task.id" :value="`after:${task.wbs || task.ref}`">
            {{ t('plan.placeAfter', { name: `${task.wbs || task.ref} ${task.name}` }) }}
          </option>
        </Select>
      </template>
      <Label for="plan-start">{{ t('plan.start') }}</Label>
      <Input id="plan-start" v-model="draft.startsOn" type="date" />
      <Label for="plan-due">{{ t('plan.due') }}</Label>
      <Input id="plan-due" v-model="draft.dueOn" type="date" />
      <p class="font-medium">{{ t('plan.preds') }}</p>
      <div v-for="(pred, index) in draft.preds" :key="index" class="flex gap-2">
        <Select v-model="pred.ref" :aria-label="t('plan.preds')">
          <option value="">{{ t('plan.tipNone') }}</option>
          <option v-for="task in predChoices" :key="task.id" :value="task.wbs || task.ref">
            {{ task.wbs || task.ref }} {{ task.name }}
          </option>
        </Select>
        <Select v-model="pred.kind" :aria-label="t('plan.preds')">
          <option value="FS">{{ t('plan.kindFS') }}</option>
          <option value="SS">{{ t('plan.kindSS') }}</option>
        </Select>
        <Button
          type="button"
          variant="ghost"
          class="shrink-0 px-2"
          :aria-label="removePredName(pred.ref)"
          :title="String(removePredName(pred.ref))"
          @click="draft.preds.splice(index, 1)"
        >
          <X :size="16" :stroke-width="1.5" aria-hidden="true" />
        </Button>
      </div>
      <Button type="button" variant="ghost" class="justify-self-start" @click="addPred">{{
        t('plan.addPred')
      }}</Button>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="editing = null">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-plan">{{ t('plan.savePlan') }}</Button>
    </template>
  </Sheet>

  <Dialog :open="showLines" :title="t('plan.manageTitle')" @close="showLines = false">
    <Alert v-if="formError">{{ plainError(translate, formError) }}</Alert>
    <ul class="space-y-3">
      <li v-for="(line, index) in plan?.lines ?? []" :key="line.id" class="grid gap-2">
        <Label :for="`line-name-${line.id}`">{{ t('plan.lineName') }}</Label>
        <Input :id="`line-name-${line.id}`" v-model="names[line.id]" :disabled="!allows('edit')" />
        <div class="flex flex-wrap gap-2">
          <Button
            v-if="allows('edit')"
            type="button"
            variant="ghost"
            @click="renameLine(line.id)"
            >{{ t('plan.saveName') }}</Button
          >
          <Button
            v-if="allows('edit')"
            type="button"
            variant="ghost"
            :disabled="index === 0"
            @click="moveLine(index, -1)"
            >{{ t('plan.moveUp') }}</Button
          >
          <Button
            v-if="allows('edit')"
            type="button"
            variant="ghost"
            :disabled="index === (plan?.lines.length ?? 0) - 1"
            @click="moveLine(index, 1)"
            >{{ t('plan.moveDown') }}</Button
          >
          <Button
            v-if="allows('manage')"
            type="button"
            variant="danger"
            @click="removeLine(line.id, line.name)"
            >{{ t('plan.deleteLine') }}</Button
          >
        </div>
      </li>
    </ul>
    <form v-if="allows('edit')" class="mt-4 grid gap-2" @submit.prevent="createLine">
      <Label for="line-new">{{ t('plan.newLine') }}</Label>
      <Input id="line-new" v-model="newLine" />
      <Button type="submit" class="justify-self-start" :disabled="!newLine.trim()">{{
        t('plan.createLine')
      }}</Button>
    </form>
  </Dialog>

  <Sheet
    :open="milestoneOpen"
    :title="current ? `${current.code} ${current.name}` : t('plan.milestoneNew')"
    @close="milestoneOpen = false"
  >
    <form id="milestone-form" class="grid gap-3" @submit.prevent="saveMilestone">
      <Alert v-if="formError">{{ plainError(translate, formError) }}</Alert>
      <p v-if="hint" data-testid="plan-hint">{{ hint }}</p>
      <Label for="milestone-name">{{ t('plan.name') }}</Label>
      <Input id="milestone-name" v-model="milestone.name" :disabled="!allows('edit')" />
      <Label for="milestone-date">{{ t('plan.date') }}</Label>
      <Input id="milestone-date" v-model="milestone.date" type="date" :disabled="!allows('edit')" />
      <Label for="milestone-owner">{{ t('plan.owner') }}</Label>
      <Select id="milestone-owner" v-model="milestone.ownerId" :disabled="!allows('edit')">
        <option value="">{{ t('plan.noOwner') }}</option>
        <option v-for="person in plan?.people ?? []" :key="person.id" :value="person.id">
          {{ person.name }}
        </option>
      </Select>
      <Label for="milestone-criteria">{{ t('plan.criteria') }}</Label>
      <Textarea id="milestone-criteria" v-model="milestone.criteria" :disabled="!allows('edit')" />
      <p class="font-medium">{{ t('plan.linkedTasks') }}</p>
      <label
        v-for="task in plan?.tasks ?? []"
        :key="task.id"
        class="flex items-center gap-2 text-sm"
      >
        <input
          type="checkbox"
          :checked="milestone.tasks.includes(task.wbs || task.ref)"
          :disabled="!allows('edit')"
          @change="toggleLinked(task.wbs || task.ref)"
        />
        {{ task.wbs }} {{ task.name }}
      </label>
      <template v-if="dateChanged">
        <Label for="milestone-reason">{{ t('plan.reason') }}</Label>
        <Textarea id="milestone-reason" v-model="milestone.reason" />
      </template>
    </form>
    <section v-if="current" class="mt-4 grid gap-3">
      <template v-if="!current.reachedOn && allows('reach')">
        <p v-if="current.ready" class="text-sm">{{ t('plan.ready') }}</p>
        <Label for="milestone-reached">{{ t('plan.reachedOn') }}</Label>
        <Input id="milestone-reached" v-model="milestone.reachDate" type="date" />
        <Label for="milestone-note">{{ t('plan.reachNote') }}</Label>
        <Textarea id="milestone-note" v-model="milestone.reachNote" />
      </template>
      <template v-if="current.reachedOn && allows('manage')">
        <Label for="milestone-undo">{{ t('plan.undoReason') }}</Label>
        <Textarea id="milestone-undo" v-model="milestone.undoReason" />
      </template>
      <h3 class="font-medium">{{ t('plan.history') }}</h3>
      <p v-if="current.changes.length === 0" class="text-sm text-muted">
        {{ t('plan.noHistory') }}
      </p>
      <ul v-else class="space-y-2 text-sm">
        <li v-for="change in current.changes" :key="change.id">
          <p>{{ planDay(change.oldPlanned) }} → {{ planDay(change.newPlanned) }}</p>
          <p class="whitespace-pre-wrap">{{ change.reason }}</p>
          <p class="text-muted">
            {{ change.changedBy }}
            {{ showWhen(change.createdAt, new Date(), t('time.yesterday')) }}
          </p>
        </li>
      </ul>
    </section>
    <template #footer>
      <Button variant="ghost" type="button" @click="milestoneOpen = false">{{
        t('actions.cancel')
      }}</Button>
      <Button
        v-if="current && allows('manage')"
        type="button"
        variant="danger"
        @click="removeMilestone"
        >{{ t('plan.deleteMilestone') }}</Button
      >
      <Button
        v-if="current && !current.reachedOn && allows('reach')"
        type="button"
        variant="ghost"
        @click="reachMilestone"
        >{{ t('plan.markReached') }}</Button
      >
      <Button
        v-if="current && current.reachedOn && allows('manage')"
        type="button"
        variant="ghost"
        @click="undoReach"
        >{{ t('plan.undoReached') }}</Button
      >
      <Button v-if="allows('edit')" type="submit" form="milestone-form">{{
        t('plan.saveMilestone')
      }}</Button>
    </template>
  </Sheet>

  <TaskImportDialog
    :open="showImport"
    :project="project"
    :version="plan?.version || versionQuery"
    :title="t('plan.importWbs')"
    @close="showImport = false"
    @imported="refresh"
  />
</template>
