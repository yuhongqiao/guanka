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
