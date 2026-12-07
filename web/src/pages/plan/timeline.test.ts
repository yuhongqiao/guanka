import { describe, expect, it } from 'vitest'
import {
  dateOffset,
  dateToX,
  dayWidth,
  defaultScale,
  padRange,
  scaleTicks,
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

  it('places today as a fraction of the progress range', () => {
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-12')).toBe(50)
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-01')).toBe(0)
    expect(todayFraction('2026-12-07', '2026-12-17', '2026-12-20')).toBe(100)
    expect(todayFraction(undefined, '2026-12-17', '2026-12-12')).toBeNull()
  })
})
