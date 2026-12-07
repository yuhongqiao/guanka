<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import type { components } from '@/api/schema'
import { TriangleAlert } from '@lucide/vue'
import {
  dateOffset,
  dateToX,
  dayWidth,
  monthGroups,
  padRange,
  scaleTicks,
  type Scale,
} from './timeline'

type PlanTask = components['schemas']['PlanTask']
type PlanLine = components['schemas']['PlanLineView']
type Milestone = components['schemas']['MilestoneView']
type PlanLink = components['schemas']['PlanLink']

const columns = [
  { key: 'wbs', width: 72 },
  { key: 'name', width: 176 },
  { key: 'who', width: 88 },
  { key: 'start', width: 104 },
  { key: 'due', width: 104 },
  { key: 'days', width: 64 },
  { key: 'preds', width: 132 },
  { key: 'status', width: 112 },
  { key: 'edit', width: 72 },
] as const

const leftWidth = columns.reduce((sum, column) => sum + column.width, 0)
const offsetOf = Object.fromEntries(
  columns.map((column, index) => [
    column.key,
    columns.slice(0, index).reduce((sum, item) => sum + item.width, 0),
  ]),
)

const props = defineProps<{
  project: string
  tasks: PlanTask[]
  lines: PlanLine[]
  milestones: Milestone[]
  today: string
  scale: Scale
  canEdit: boolean
}>()
const emit = defineEmits<{ edit: [PlanTask] }>()
const { t } = useI18n()
const folded = ref<Record<string, boolean>>({})
const tip = ref<{ lines: string[]; x: number; y: number } | null>(null)

const range = computed(() => {
  const dates: string[] = []
  for (const task of props.tasks) {
    if (task.startsOn) dates.push(task.startsOn)
    if (task.dueOn) dates.push(task.dueOn)
  }
  for (const item of props.milestones) dates.push(item.date)
  return padRange(dates)
})
const width = computed(() => (range.value ? range.value.days * dayWidth(props.scale) : 0))
const months = computed(() => (range.value ? monthGroups(range.value) : []))
const ticks = computed(() => (range.value ? scaleTicks(range.value, props.scale) : []))
const scrollStyle = computed(() => {
  const day = dayWidth(props.scale)
  return {
    '--plan-day': `${day}px`,
    '--plan-tick': `${props.scale === 'week' ? day * 7 : day}px`,
    '--plan-left': `${leftWidth}px`,
  }
})

type Group = {
  id: string
  name: string
  color: string
  done: number
  total: number
  tasks: PlanTask[]
  bar: Record<string, string> | null
}

const groups = computed<Group[]>(() => {
  const out: Group[] = props.lines.map((line) => ({
    id: line.id,
    name: line.name,
    color: lineColor(line.color),
    done: line.progress.done,
    total: line.progress.total,
    tasks: props.tasks.filter((task) => task.lineId === line.id),
    bar: null,
  }))
  const loose = props.tasks.filter((task) => !task.lineId && (task.startsOn || task.dueOn))
  if (loose.length > 0) {
    const counted = loose.filter((task) => task.status !== 'cancelled')
    out.push({
      id: 'none',
      name: String(t('plan.unassigned')),
      color: 'var(--color-muted)',
      done: counted.filter((task) => task.status === 'pending_review' || task.status === 'passed')
        .length,
      total: counted.length,
      tasks: loose,
      bar: null,
    })
  }
  return out.map((group) => ({ ...group, bar: rangeBar(group.tasks, group.color) }))
})

function lineColor(color: number) {
  const index = (((color % 8) + 8) % 8) + 1
  return `var(--plan-${index})`
}

function taskColor(task: PlanTask) {
  if (!task.lineId) return 'var(--color-muted)'
  const line = props.lines.find((item) => item.id === task.lineId)
  return lineColor(line?.color ?? 0)
}

function kindOf(kind?: string) {
  return kind?.toUpperCase() === 'SS' ? 'SS' : 'FS'
}

function predText(links: PlanLink[]) {
  return links.map((link) => `${link.wbs || link.ref} ${kindOf(link.kind)}`).join('；')
}

function statusText(task: PlanTask) {
  if (task.overdueDays > 0) return String(t('plan.overdueDays', { count: task.overdueDays }))
  return String(t(`taskStatus.${task.status}`))
}

function tipLines(task: PlanTask) {
  return [
    task.name,
    String(t('plan.tipRange', { start: task.startsOn || '—', due: task.dueOn || '—' })),
    String(t('plan.tipDays', { count: task.workdays })),
    statusText(task),
    task.predecessors.length > 0
      ? String(t('plan.tipPreds', { text: predText(task.predecessors) }))
      : String(t('plan.tipNone')),
    ...task.conflicts,
    ...task.unfinished,
  ]
}

function barStyle(task: PlanTask): Record<string, string> | null {
  const axis = range.value
  if (!axis) return null
  const scale = props.scale
  const color = taskColor(task)
  if (!task.startsOn && task.dueOn) {
    const x = dateToX(axis.start, task.dueOn, scale)
    if (x == null) return null
    return { left: `${x}px`, width: '8px', '--bar': color }
  }
  if (!task.startsOn || !task.dueOn) return null
  const left = dateToX(axis.start, task.startsOn, scale)
  const begin = dateOffset(axis.start, task.startsOn)
  const end = dateOffset(axis.start, task.dueOn)
  if (left == null || begin == null || end == null) return null
  return {
    left: `${left}px`,
    width: `${Math.max(end - begin + 1, 1) * dayWidth(scale)}px`,
    '--bar': color,
  }
}

function rangeBar(tasks: PlanTask[], color: string): Record<string, string> | null {
  const axis = range.value
  if (!axis) return null
  const starts = tasks.flatMap((task) => (task.startsOn ? [task.startsOn] : []))
  const dues = tasks.flatMap((task) => (task.dueOn ? [task.dueOn] : []))
  if (starts.length === 0 && dues.length === 0) return null
  const start = [...(starts.length > 0 ? starts : dues)].sort()[0] ?? ''
  const end = [...(dues.length > 0 ? dues : starts)].sort().at(-1) ?? ''
  const left = dateToX(axis.start, start, props.scale)
  const begin = dateOffset(axis.start, start)
  const last = dateOffset(axis.start, end)
  if (left == null || begin == null || last == null) return null
  return {
    left: `${left}px`,
    width: `${Math.max(last - begin + 1, 1) * dayWidth(props.scale)}px`,
    '--bar': color,
  }
}

function guideX(date: string) {
  const axis = range.value
  if (!axis) return null
  const offset = dateOffset(axis.start, date)
  if (offset == null || offset < 0 || offset > axis.days) return null
  return dateToX(axis.start, date, props.scale)
}

function toggle(id: string) {
  folded.value = { ...folded.value, [id]: !folded.value[id] }
}

function openTip(event: Event, lines: string[]) {
  const node = event.currentTarget
  if (!(node instanceof HTMLElement)) return
  const box = node.getBoundingClientRect()
  const below = window.innerHeight - box.bottom
  tip.value = { lines, x: box.left, y: below < 140 ? Math.max(8, box.top - 140) : box.bottom + 8 }
}

function closeTip() {
  tip.value = null
}

function header(key: string) {
  if (key === 'name') return t('plan.work')
  if (key === 'who') return t('plan.who')
  if (key === 'days') return t('plan.workdays')
  if (key === 'preds') return t('plan.preds')
  if (key === 'edit') return t('plan.edit')
  if (key === 'start') return t('plan.start')
  if (key === 'due') return t('plan.due')
  if (key === 'status') return t('plan.status')
  return t('plan.wbs')
}
</script>

<template>
  <div
    class="plan-scroll"
    role="table"
    data-testid="plan-gantt"
    :data-scale="scale"
    :style="scrollStyle"
    @scroll="closeTip"
  >
    <div class="plan-row plan-head" role="row">
      <div class="plan-sticky plan-corner" :style="{ width: `${leftWidth}px` }">
        <div
          v-for="column in columns"
          :key="column.key"
          class="plan-cell"
          role="columnheader"
          :style="{ width: `${column.width}px` }"
        >
          {{ header(column.key) }}
        </div>
      </div>
      <div v-if="range" class="plan-time plan-head-time" :style="{ width: `${width}px` }">
        <div class="plan-months">
          <span
            v-for="month in months"
            :key="`${month.year}-${month.month}`"
            class="plan-tick"
            :style="{ width: `${month.days * dayWidth(scale)}px` }"
            >{{ t('plan.month', { year: month.year, month: month.month }) }}</span
          >
        </div>
        <div class="plan-days">
          <span
            v-for="tick in ticks"
            :key="tick.date"
            class="plan-tick"
            :style="{ width: `${tick.days * dayWidth(scale)}px` }"
            >{{ tick.label }}</span
          >
        </div>
        <span
          v-for="item in milestones"
          v-show="guideX(item.date) != null"
          :key="item.id"
          class="plan-diamond-wrap"
          :style="{ left: `${guideX(item.date) ?? 0}px` }"
        >
          <i class="plan-diamond" />
          {{ item.code }}
        </span>
      </div>
    </div>
    <div v-if="range" class="plan-guides" aria-hidden="true">
      <div
        v-if="guideX(today) != null"
        class="plan-today"
        :style="{ left: `${guideX(today)}px` }"
      />
      <div
        v-for="item in milestones"
        v-show="guideX(item.date) != null"
        :key="item.id"
        class="plan-guide"
        :style="{ left: `${guideX(item.date) ?? 0}px` }"
      />
    </div>
    <div role="rowgroup">
      <div v-for="group in groups" :key="group.id">
        <div class="plan-row" role="row">
          <button
            type="button"
            class="plan-sticky plan-group"
            :style="{ width: `${leftWidth}px` }"
            :aria-expanded="!folded[group.id]"
            :aria-label="
              folded[group.id]
                ? t('plan.expand', { name: group.name })
                : t('plan.fold', { name: group.name })
            "
            @click="toggle(group.id)"
          >
            <i class="plan-swatch" :style="{ background: group.color }" />
            <span>{{ group.name }}</span>
            <span class="text-muted">{{
              t('plan.doneCount', { done: group.done, total: group.total })
            }}</span>
          </button>
          <div class="plan-time plan-lane" aria-hidden="true" :style="{ width: `${width}px` }">
            <i v-if="group.bar" class="plan-range" :style="group.bar" />
          </div>
        </div>
        <div class="plan-fold" :data-closed="folded[group.id] ? '' : undefined">
          <div class="plan-fold-inner" :inert="folded[group.id] ? true : undefined">
            <div v-for="task in group.tasks" :key="task.id" class="plan-row" role="row">
              <div
                v-for="column in columns"
                :key="column.key"
                class="plan-cell plan-sticky"
                role="cell"
                :style="{ left: `${offsetOf[column.key]}px`, width: `${column.width}px` }"
              >
                <template v-if="column.key === 'wbs'">{{ task.wbs || '—' }}</template>
                <template v-else-if="column.key === 'name'">
                  <span class="plan-name">
                    <RouterLink :to="`/projects/${project}/tasks/${task.id}`">{{
                      task.name
                    }}</RouterLink>
                    <span class="plan-code">{{ task.code }}</span>
                  </span>
                </template>
                <template v-else-if="column.key === 'who'">{{
                  task.assignee || t('plan.unclaimed')
                }}</template>
                <template v-else-if="column.key === 'start'">{{ task.startsOn || '—' }}</template>
                <template v-else-if="column.key === 'due'">{{ task.dueOn || '—' }}</template>
                <template v-else-if="column.key === 'days'">{{
                  task.startsOn || task.dueOn ? task.workdays : '—'
                }}</template>
                <template v-else-if="column.key === 'preds'">{{
                  task.predecessors.length ? predText(task.predecessors) : '—'
                }}</template>
                <template v-else-if="column.key === 'status'">
                  <span :class="{ 'text-danger': task.overdueDays > 0 }">{{
                    statusText(task)
                  }}</span>
                  <button
                    v-if="task.conflicts.length || task.unfinished.length"
                    type="button"
                    class="plan-warn ml-1 text-warning"
                    data-testid="plan-conflict"
                    :aria-label="t('plan.conflict')"
                    @mouseenter="openTip($event, [...task.conflicts, ...task.unfinished])"
                    @focus="openTip($event, [...task.conflicts, ...task.unfinished])"
                    @mouseleave="closeTip"
                    @blur="closeTip"
                  >
                    <TriangleAlert :size="14" :stroke-width="1.5" aria-hidden="true" />
                  </button>
                </template>
                <button
                  v-else-if="column.key === 'edit' && canEdit"
                  type="button"
                  data-testid="plan-edit"
                  @click="emit('edit', task)"
                >
                  {{ t('plan.edit') }}
                </button>
              </div>
              <div class="plan-time plan-lane" role="cell" :style="{ width: `${width}px` }">
                <button
                  v-if="barStyle(task)"
                  type="button"
                  class="plan-bar"
                  data-testid="plan-bar"
                  :class="[
                    `is-${task.status}`,
                    {
                      'is-overdue': task.overdueDays > 0,
                      'is-mark': !task.startsOn && !!task.dueOn,
                    },
                  ]"
                  :style="barStyle(task) ?? undefined"
                  :aria-label="tipLines(task).join(' · ')"
                  @mouseenter="openTip($event, tipLines(task))"
                  @focus="openTip($event, tipLines(task))"
                  @mouseleave="closeTip"
                  @blur="closeTip"
                >
                  <span v-if="task.status === 'passed'">✓</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
    <Transition name="plan-tip">
      <div
        v-if="tip"
        class="plan-tip"
        data-testid="plan-tip"
        aria-hidden="true"
        :style="{ left: `${tip.x}px`, top: `${tip.y}px` }"
      >
        <p v-for="(line, index) in tip.lines" :key="index">{{ line }}</p>
      </div>
    </Transition>
  </div>
</template>
