<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import type { components } from '@/api/schema'
import { Pencil, TriangleAlert } from '@lucide/vue'
import Button from '@/components/ui/button.vue'
import { planDay } from '@/lib/date'
import {
  columnWidth,
  dateOffset,
  dateToX,
  dayWidth,
  milestoneCodeShown,
  monthGroups,
  padRange,
  scaleTicks,
  timelineScrollLeft,
  type ColumnKey,
  type Scale,
} from './timeline'

type PlanTask = components['schemas']['PlanTask']
type PlanLine = components['schemas']['PlanLineView']
type Milestone = components['schemas']['MilestoneView']
type PlanLink = components['schemas']['PlanLink']
type Column = { key: ColumnKey; width: number; pinned: boolean; left: number }

const props = defineProps<{
  project: string
  tasks: PlanTask[]
  lines: PlanLine[]
  milestones: Milestone[]
  today: string
  scale: Scale
  canEdit: boolean
  version?: string
}>()
const emit = defineEmits<{ edit: [PlanTask]; 'update:scale': [Scale] }>()
const { t } = useI18n()
const folded = ref<Record<string, boolean>>({})
const showDates = ref(false)
const wide = ref(true)
const tip = ref<{ lines: string[]; x: number; y: number } | null>(null)
const scroller = ref<HTMLElement | null>(null)
const follow = ref(true)
let media: MediaQueryList | null = null
let placed = ''
let wanted: number | null = null

function readWide() {
  return typeof window.matchMedia !== 'function' || window.matchMedia('(min-width: 768px)').matches
}

function onMedia() {
  wide.value = readWide()
}

onMounted(() => {
  wide.value = readWide()
  if (typeof window.matchMedia === 'function') {
    media = window.matchMedia('(min-width: 768px)')
    media.addEventListener('change', onMedia)
  }
  placeToday()
})

onUnmounted(() => media?.removeEventListener('change', onMedia))

const columns = computed<Column[]>(() => {
  const keys: ColumnKey[] = ['wbs', 'name', 'who']
  if (!wide.value || showDates.value) keys.push('start', 'due', 'days', 'preds')
  keys.push('status')
  if (props.canEdit) keys.push('edit')
  let left = 0
  return keys.map((key) => {
    const width = columnWidth[key]
    const pinned = wide.value || key === 'wbs' || key === 'name'
    const column = { key, width, pinned, left: pinned ? left : 0 }
    if (pinned) left += width
    return column
  })
})
const pinnedWidth = computed(() =>
  columns.value.filter((column) => column.pinned).reduce((sum, column) => sum + column.width, 0),
)
const looseWidth = computed(() =>
  columns.value.filter((column) => !column.pinned).reduce((sum, column) => sum + column.width, 0),
)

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
    '--plan-left': `${pinnedWidth.value}px`,
  }
})

function placeToday() {
  const key = `${props.version ?? ''}|${props.scale}`
  if (key !== placed) {
    placed = key
    follow.value = true
  }
  if (!follow.value || !wide.value) return
  const el = scroller.value
  const axis = range.value
  if (!el || !axis) return
  const offset = dateOffset(axis.start, props.today)
  const todayOffset = offset != null && offset >= 0 && offset < axis.days ? offset : null
  const left = timelineScrollLeft({
    todayOffset,
    dayPx: dayWidth(props.scale),
    days: axis.days,
    viewport: el.clientWidth,
    pinned: pinnedWidth.value,
  })
  wanted = left
  el.scrollLeft = left
  wanted = el.scrollLeft
  follow.value = true
}

watch(
  () =>
    [
      props.version ?? '',
      props.scale,
      range.value?.start ?? '',
      range.value?.end ?? '',
      pinnedWidth.value,
      wide.value,
    ] as const,
  () => placeToday(),
  { flush: 'post' },
)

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

const markShown = computed(() => {
  const marks = props.milestones.flatMap((item) => {
    const x = guideX(item.date)
    return x == null ? [] : [{ id: item.id, x, code: item.code }]
  })
  const flags = milestoneCodeShown(marks)
  return new Map(marks.map((mark, index) => [mark.id, flags[index] === true]))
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

function cellText(task: PlanTask, key: ColumnKey) {
  if (key === 'wbs') return task.wbs || '—'
  if (key === 'who') return task.assignee || String(t('plan.unclaimed'))
  if (key === 'start') return task.startsOn || '—'
  if (key === 'due') return task.dueOn || '—'
  if (key === 'days') return task.startsOn || task.dueOn ? String(task.workdays) : '—'
  if (key === 'preds') return task.predecessors.length ? predText(task.predecessors) : '—'
  if (key === 'status') return statusText(task)
  return ''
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

function markText(item: Milestone) {
  return `${item.code} ${item.name} ${planDay(item.date)}`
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

function onScroll() {
  closeTip()
  const el = scroller.value
  if (!el || wanted == null) return
  if (Math.abs(el.scrollLeft - wanted) <= 1) return
  follow.value = false
}

function header(key: ColumnKey) {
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

function cellStyle(column: Column) {
  return {
    width: `${column.width}px`,
    left: column.pinned ? `${column.left}px` : undefined,
  }
}
</script>

<template>
  <div v-if="wide && range" class="mb-3 flex flex-wrap gap-2">
    <Button
      variant="ghost"
      :aria-pressed="scale === 'day' ? 'true' : 'false'"
      @click="emit('update:scale', 'day')"
      >{{ t('plan.scaleDay') }}</Button
    >
    <Button
      variant="ghost"
      :aria-pressed="scale === 'week' ? 'true' : 'false'"
      @click="emit('update:scale', 'week')"
      >{{ t('plan.scaleWeek') }}</Button
    >
    <Button
      variant="ghost"
      :aria-pressed="showDates ? 'true' : 'false'"
      data-testid="plan-dates"
      @click="showDates = !showDates"
      >{{ t('plan.showDates') }}</Button
    >
  </div>
  <div
    ref="scroller"
    class="plan-scroll"
    role="table"
    data-testid="plan-gantt"
    :data-scale="scale"
    :style="scrollStyle"
    @scroll="onScroll"
  >
    <div class="plan-row plan-head" role="row">
      <div
        v-for="column in columns"
        :key="column.key"
        class="plan-cell"
        :class="{ 'plan-sticky': column.pinned }"
        role="columnheader"
        :data-column="column.key"
        :style="cellStyle(column)"
      >
        <span v-if="column.key === 'edit'" class="sr-only">{{ header(column.key) }}</span>
        <span v-else :title="String(header(column.key))">{{ header(column.key) }}</span>
      </div>
      <div v-if="wide && range" class="plan-time plan-head-time" :style="{ width: `${width}px` }">
        <div class="plan-months">
          <span
            v-for="month in months"
            :key="`${month.year}-${month.month}`"
            class="plan-month"
            :style="{ width: `${month.days * dayWidth(scale)}px` }"
          >
            <span class="plan-month-name" :style="{ left: `${pinnedWidth}px` }">{{
              t('plan.month', { year: month.year, month: month.month })
            }}</span>
          </span>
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
        <div class="plan-marks">
          <button
            v-for="item in milestones"
            v-show="guideX(item.date) != null"
            :key="item.id"
            type="button"
            class="plan-mark"
            data-testid="plan-mark"
            :style="{ left: `${guideX(item.date) ?? 0}px` }"
            :aria-label="markText(item)"
            @mouseenter="openTip($event, [item.code, item.name, planDay(item.date)])"
            @focus="openTip($event, [item.code, item.name, planDay(item.date)])"
            @mouseleave="closeTip"
            @blur="closeTip"
          >
            <i class="plan-diamond" />
            <span v-if="markShown.get(item.id)">{{ item.code }}</span>
          </button>
        </div>
      </div>
    </div>
    <div class="plan-body" role="rowgroup">
      <div v-if="wide && range" class="plan-guides" aria-hidden="true">
        <div
          v-if="guideX(today) != null"
          class="plan-today"
          data-testid="plan-today"
          :style="{ left: `${guideX(today)}px` }"
        />
        <div
          v-for="item in milestones"
          v-show="guideX(item.date) != null"
          :key="item.id"
          class="plan-guide"
          data-testid="plan-guide"
          :style="{ left: `${guideX(item.date) ?? 0}px` }"
        />
      </div>
      <div v-for="group in groups" :key="group.id">
        <div class="plan-row" role="row">
          <button
            type="button"
            class="plan-sticky plan-group"
            :style="{ width: `${pinnedWidth}px` }"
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
          <div v-if="looseWidth > 0" aria-hidden="true" :style="{ width: `${looseWidth}px` }" />
          <div
            v-if="wide && range"
            class="plan-time plan-lane"
            aria-hidden="true"
            :style="{ width: `${width}px` }"
          >
            <i v-if="group.bar" class="plan-range" :style="group.bar" />
          </div>
        </div>
        <div class="plan-fold" :data-closed="folded[group.id] ? '' : undefined">
          <div class="plan-fold-inner" :inert="folded[group.id] ? true : undefined">
            <div v-for="task in group.tasks" :key="task.id" class="plan-row" role="row">
              <div
                v-for="column in columns"
                :key="column.key"
                class="plan-cell"
                :class="{ 'plan-sticky': column.pinned }"
                role="cell"
                :data-column="column.key"
                :style="cellStyle(column)"
                :title="
                  column.key === 'who' && !task.assignee ? String(t('plan.unclaimed')) : undefined
                "
              >
                <template v-if="column.key === 'name'">
                  <span class="plan-name">
                    <RouterLink :to="`/projects/${project}/tasks/${task.id}`" :title="task.name">{{
                      task.name
                    }}</RouterLink>
                    <span class="plan-code" :title="task.code">{{ task.code }}</span>
                  </span>
                </template>
                <template v-else-if="column.key === 'status'">
                  <span
                    :class="{ 'text-danger': task.overdueDays > 0 }"
                    :title="statusText(task)"
                    >{{ statusText(task) }}</span
                  >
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
                  v-else-if="column.key === 'edit'"
                  type="button"
                  class="plan-icon"
                  data-testid="plan-edit"
                  :aria-label="t('plan.editRow', { label: task.wbs || task.code, name: task.name })"
                  @click="emit('edit', task)"
                >
                  <Pencil :size="16" :stroke-width="1.5" aria-hidden="true" />
                </button>
                <template v-else-if="column.key === 'who' && !task.assignee">
                  <span aria-hidden="true">—</span>
                  <span class="sr-only">{{ t('plan.unclaimed') }}</span>
                </template>
                <span v-else :title="cellText(task, column.key)">{{
                  cellText(task, column.key)
                }}</span>
              </div>
              <div
                v-if="wide && range"
                class="plan-time plan-lane"
                role="cell"
                :style="{ width: `${width}px` }"
              >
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
