import { describe, expect, it } from 'vitest'
import { planDay, showDate, showDateTime, showWhen } from './date'

const now = new Date(2026, 10, 30, 15, 4, 0)

function at(day: number, hours: number, minutes: number) {
  return new Date(2026, 10, day, hours, minutes, 0).toISOString()
}

describe('showWhen', () => {
  it('shows the time today, yesterday as a word, and a date before that', () => {
    expect(showWhen(at(30, 10, 42), now, '昨天')).toBe('10:42')
    expect(showWhen(at(29, 8, 0), now, '昨天')).toBe('昨天')
    expect(showWhen(at(28, 9, 2), now, '昨天')).toBe('2026-11-28')
    expect(showWhen('2026-11-28', now, '昨天')).toBe('2026-11-28')
    expect(showWhen(undefined, now)).toBe('')
  })

  it('uses the caller’s word for yesterday', () => {
    expect(showWhen(at(29, 8, 0), now, 'Yesterday')).toBe('Yesterday')
  })
})

describe('planDay', () => {
  it('drops the year and the leading zero on the month', () => {
    expect(planDay('2026-12-11')).toBe('12-11')
    expect(planDay('2026-01-05')).toBe('1-05')
    expect(planDay('12-11')).toBe('12-11')
  })
})

describe('showDate', () => {
  it('keeps a date and uses the local calendar for a timestamp', () => {
    expect(showDate('2026-11-28')).toBe('2026-11-28')
    expect(showDate(undefined)).toBe('')
    expect(showDate(new Date(2026, 11, 4, 7, 49, 0).toISOString())).toBe('2026-12-04')
    expect(showDate('not-a-date')).toBe('not-a-date')
  })
})

describe('showDateTime', () => {
  it('writes the date and the clock for today, yesterday, and earlier', () => {
    expect(showDateTime(at(30, 10, 42))).toBe('2026-11-30 10:42')
    expect(showDateTime(at(29, 8, 0))).toBe('2026-11-29 08:00')
    expect(showDateTime(at(28, 9, 2))).toBe('2026-11-28 09:02')
    expect(showDateTime('2026-11-28')).toBe('2026-11-28')
    expect(showDateTime(undefined)).toBe('')
  })
})
