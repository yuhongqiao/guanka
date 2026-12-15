import { describe, expect, it } from 'vitest'
import {
  columnWidth,
  dateOffset,
  dateToX,
  dayWidth,
  defaultScale,
  latinFits,
  milestoneCodeShown,
  padRange,
  scaleTicks,
  timelineScrollLeft,
  todayFraction,
} from './timeline'

describe('plan timeline', () => {
  it('pads a mid-week span out to Monday and Sunday', () => {
    expect(padRange(['2026-12-09', '2026-12-11'])).toEqual({
      start: '2026-12-07',
      end: '2026-12-13',
      days: 7,
    })
    expect(padRange([])).toBeNull()
    expect(padRange(['not-a-date'])).toBeNull()
  })

  it('uses days up to 60 and weeks after that', () => {
    expect(defaultScale(7)).toBe('day')
    expect(defaultScale(60)).toBe('day')
    expect(defaultScale(61)).toBe('week')
  })

  it('maps a date onto the axis', () => {
    const start = '2026-12-07'
    expect(dateOffset(start, start)).toBe(0)
    expect(dateOffset(start, '2026-12-08')).toBe(1)
    expect(dateToX(start, start, 'day')).toBe(0)
    expect(dateToX(start, '2026-12-08', 'day')).toBe(dayWidth('day'))
    expect(dateToX(start, '2026-12-08', 'week')).toBe(dayWidth('week'))
    expect(dateToX(start, 'nope', 'day')).toBeNull()
  })

  it('draws one tick per day or per week', () => {
    const range = { start: '2026-12-07', end: '2026-12-13', days: 7 }
    expect(scaleTicks(range, 'day')).toHaveLength(7)
    expect(scaleTicks(range, 'week')).toEqual([{ label: '12-07', days: 7, date: '2026-12-07' }])
  })

  it('scrolls today to about a third of the visible timeline', () => {
    const cases = [
      {
        name: 'mid span',
        input: { todayOffset: 21, dayPx: 28, days: 49, viewport: 1280, pinned: 544 },
        left: 343,
      },
      {
        name: 'outside the axis',
        input: { todayOffset: null, dayPx: 28, days: 49, viewport: 1280, pinned: 544 },
        left: 0,
      },
      {
        name: 'already at the start',
        input: { todayOffset: 0, dayPx: 28, days: 49, viewport: 1280, pinned: 544 },
        left: 0,
      },
      {
        name: 'clamped at the end',
        input: { todayOffset: 48, dayPx: 28, days: 49, viewport: 800, pinned: 544 },
        left: 1116,
      },
    ]
    for (const item of cases) {
      expect(timelineScrollLeft(item.input), item.name).toBe(item.left)
    }
  })

  it('drops a later milestone code when the labels would overlap', () => {
    expect(
      milestoneCodeShown([
        { x: 0, code: 'M1' },
        { x: 80, code: 'M2' },
      ]),
    ).toEqual([true, true])
    expect(
      milestoneCodeShown([
        { x: 0, code: 'M1' },
        { x: 12, code: 'M2' },
      ]),
    ).toEqual([true, false])
    expect(
      milestoneCodeShown([
        { x: 10, code: 'M2' },
        { x: 0, code: 'M1' },
        { x: 200, code: 'M3' },
      ]),
    ).toEqual([false, true, true])
  })

  it('gives the status and workday columns enough room for the English words', () => {
    expect(latinFits('4 days overdue', columnWidth.status)).toBe(true)
    expect(latinFits('Workdays', columnWidth.days)).toBe(true)
  })

  it('places today as a fraction of the progress range', () => {
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-12')).toBe(50)
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-01')).toBe(0)
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-20')).toBe(100)
    expect(todayFraction(undefined, '2026-12-17', '2026-12-12')).toBeNull()
  })
})
