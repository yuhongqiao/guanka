// Positions for the sprint burndown. Dates stay YYYY-MM-DD strings; only the
// day index uses UTC, so the axis does not shift with the viewer's timezone.

export type BurndownInputPoint = { day: string; value: number }

export type BurndownPoint = { x: number; y: number; day: string; label: string }

export type BurndownChart = {
  viewBox: string
  plotLeft: number
  plotRight: number
  plotTop: number
  plotBottom: number
  axisTop: number
  axisBase: number
  labelY: number
  startLabel: string
  endLabel: string
  maxLabel: string
  zeroLabel: string
  ideal: string
  actual: string
  points: BurndownPoint[]
  last: { x: number; y: number; text: string; anchor: 'start' | 'end' }
}

const WIDTH = 360
const HEIGHT = 140
const LEFT = 44
const RIGHT = 320
const TOP = 16
const BOTTOM = 108

function dayNumber(day: string) {
  const [year, month, date] = day.split('-').map(Number)
  if (!year || !month || !date) return 0
  return Math.floor(Date.UTC(year, month - 1, date) / 86400000)
}

function shortDay(day: string) {
  const parts = day.split('-')
  if (parts.length < 3) return day
  return `${parts[1]}-${parts[2]}`
}

function formatCount(value: number) {
  if (!Number.isFinite(value)) return '0'
  const rounded = Math.round(value * 10) / 10
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1)
}

function round(value: number) {
  return Math.round(value * 10) / 10
}

export function layoutBurndown(input: {
  startsOn: string
  endsOn: string
  points: BurndownInputPoint[]
}): BurndownChart | null {
  const points = input.points
    .filter((point) => point.day)
    .slice()
    .sort((a, b) => a.day.localeCompare(b.day))
  if (points.length === 0) return null

  let start = input.startsOn || points[0]?.day || ''
  let end = input.endsOn || points[points.length - 1]?.day || ''
  for (const point of points) {
    if (point.day < start) start = point.day
    if (point.day > end) end = point.day
  }
  if (start > end) {
    const swap = start
    start = end
    end = swap
  }

  const span = dayNumber(end) - dayNumber(start)
  const max = Math.max(0, ...points.map((point) => point.value))
  const xOf = (day: string) => {
    if (span <= 0) return (LEFT + RIGHT) / 2
    return LEFT + ((dayNumber(day) - dayNumber(start)) / span) * (RIGHT - LEFT)
  }
  const yOf = (value: number) => {
    if (max <= 0) return BOTTOM
    return TOP + (1 - value / max) * (BOTTOM - TOP)
  }

  const placed = points.map((point) => ({
    x: round(xOf(point.day)),
    y: round(yOf(point.value)),
    day: shortDay(point.day),
    label: formatCount(point.value),
  }))
  const lastPoint = placed[placed.length - 1]
  if (!lastPoint) return null
  const flip = lastPoint.x > RIGHT - 28
  const first = points[0]
  const idealStart = first ? yOf(first.value) : BOTTOM

  return {
    viewBox: `0 0 ${WIDTH} ${HEIGHT}`,
    plotLeft: LEFT,
    plotRight: RIGHT,
    plotTop: TOP,
    plotBottom: BOTTOM,
    axisTop: TOP + 4,
    axisBase: BOTTOM,
    labelY: BOTTOM + 18,
    startLabel: shortDay(start),
    endLabel: shortDay(end),
    maxLabel: formatCount(max),
    zeroLabel: '0',
    ideal: `${round(xOf(start))},${round(idealStart)} ${round(xOf(end))},${round(yOf(0))}`,
    actual: placed.map((point) => `${point.x},${point.y}`).join(' '),
    points: placed,
    last: {
      x: round(flip ? lastPoint.x - 8 : lastPoint.x + 8),
      y: lastPoint.y,
      text: lastPoint.label,
      anchor: flip ? 'end' : 'start',
    },
  }
}
