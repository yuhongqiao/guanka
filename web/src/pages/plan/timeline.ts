const DAY = 86_400_000

export type Scale = 'day' | 'week'

export type Range = {
  start: string
  end: string
  days: number
}

export type Tick = {
  label: string
  days: number
  date: string
}

export function parseDay(iso: string): number | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso)
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  const stamp = Date.UTC(year, month - 1, day)
  const check = new Date(stamp)
  if (
    check.getUTCFullYear() !== year ||
    check.getUTCMonth() !== month - 1 ||
    check.getUTCDate() !== day
  ) {
    return null
  }
  return stamp
}

export function formatDay(stamp: number): string {
  const date = new Date(stamp)
  const month = String(date.getUTCMonth() + 1).padStart(2, '0')
  const day = String(date.getUTCDate()).padStart(2, '0')
  return `${date.getUTCFullYear()}-${month}-${day}`
}

export function mondayOnOrBefore(stamp: number): number {
  const day = new Date(stamp).getUTCDay()
  const delta = day === 0 ? 6 : day - 1
  return stamp - delta * DAY
}

export function sundayOnOrAfter(stamp: number): number {
  const day = new Date(stamp).getUTCDay()
  const delta = day === 0 ? 0 : 7 - day
  return stamp + delta * DAY
}

/** Pad the earliest and latest dates out to Monday and Sunday. No dates means no axis. */
export function padRange(dates: string[]): Range | null {
  const stamps = dates.flatMap((date) => {
    const stamp = parseDay(date)
    return stamp == null ? [] : [stamp]
  })
  if (stamps.length === 0) return null
  const start = mondayOnOrBefore(Math.min(...stamps))
  const end = sundayOnOrAfter(Math.max(...stamps))
  return { start: formatDay(start), end: formatDay(end), days: Math.round((end - start) / DAY) + 1 }
}

/** A span longer than 60 days opens on the week scale. */
export function defaultScale(days: number): Scale {
  return days > 60 ? 'week' : 'day'
}

export function dayWidth(scale: Scale): number {
  return scale === 'week' ? 16 : 28
}

export function dateOffset(start: string, date: string): number | null {
  const from = parseDay(start)
  const to = parseDay(date)
  if (from == null || to == null) return null
  return Math.round((to - from) / DAY)
}

export function dateToX(start: string, date: string, scale: Scale): number | null {
  const offset = dateOffset(start, date)
  if (offset == null) return null
  return offset * dayWidth(scale)
}

export function monthGroups(range: Range): { year: number; month: number; days: number }[] {
  const groups: { year: number; month: number; days: number }[] = []
  const start = parseDay(range.start)
  if (start == null) return groups
  for (let index = 0; index < range.days; index += 1) {
    const date = new Date(start + index * DAY)
    const year = date.getUTCFullYear()
    const month = date.getUTCMonth() + 1
    const last = groups.at(-1)
    if (last && last.year === year && last.month === month) last.days += 1
    else groups.push({ year, month, days: 1 })
  }
  return groups
}

export function scaleTicks(range: Range, scale: Scale): Tick[] {
  const ticks: Tick[] = []
  const start = parseDay(range.start)
  if (start == null) return ticks
  const step = scale === 'week' ? 7 : 1
  for (let left = range.days; left > 0; left -= step) {
    const cursor = start + (range.days - left) * DAY
    const date = new Date(cursor)
    const label =
      scale === 'week'
        ? `${date.getUTCMonth() + 1}-${String(date.getUTCDate()).padStart(2, '0')}`
        : String(date.getUTCDate())
    ticks.push({ label, days: Math.min(step, left), date: formatDay(cursor) })
  }
  return ticks
}

export const columnWidth = {
  wbs: 56,
  name: 200,
  who: 80,
  start: 100,
  due: 100,
  days: 72,
  preds: 128,
  status: 128,
  edit: 40,
} as const

export type ColumnKey = keyof typeof columnWidth

/** 14px Latin text plus the 16px of horizontal cell padding. */
export function latinFits(text: string, width: number): boolean {
  return text.length * 7 + 16 <= width
}

const markDiamond = 8
const markGap = 4
const markChar = 7

/**
 * Later milestones drop the code when it would sit on the previous label.
 * A diamond is 8px, centered on the day, with a 4px gap and about 7px per character.
 */
export function milestoneCodeShown(marks: { x: number; code: string }[]): boolean[] {
  const order = marks
    .map((mark, index) => ({ ...mark, index }))
    .sort((left, right) => left.x - right.x || left.index - right.index)
  const shown = marks.map(() => true)
  let end = Number.NEGATIVE_INFINITY
  for (const mark of order) {
    const origin = mark.x - markDiamond / 2
    if (origin < end) {
      shown[mark.index] = false
      end = Math.max(end, mark.x + markDiamond / 2)
      continue
    }
    end = mark.x + markDiamond / 2 + markGap + mark.code.length * markChar
  }
  return shown
}

/**
 * Horizontal scroll that puts today about one third across the visible timeline.
 * todayOffset is null when today is outside the axis. The result is 0 in that case.
 */
export function timelineScrollLeft(input: {
  todayOffset: number | null
  dayPx: number
  days: number
  viewport: number
  pinned: number
}): number {
  if (input.todayOffset == null || input.days <= 0) return 0
  const visible = Math.max(input.viewport - input.pinned, 0)
  const max = Math.max(input.days * input.dayPx - visible, 0)
  const raw = input.todayOffset * input.dayPx - visible / 3
  return Math.min(max, Math.max(0, Math.round(raw)))
}

/** Where "due by today" sits on a progress range. This is a date fraction, not a schedule rule. */
export function todayFraction(
  start: string | undefined,
  end: string | undefined,
  today: string,
): number | null {
  if (!start || !end) return null
  const span = dateOffset(start, end)
  const pos = dateOffset(start, today)
  if (span == null || pos == null) return null
  if (span <= 0) return pos === 0 ? 100 : null
  return Math.min(100, Math.max(0, (pos / span) * 100))
}
