import { describe, expect, it } from 'vitest'
import { layoutBurndown } from './burndown'

describe('layoutBurndown', () => {
  it('places one snapshot on its date and keeps the point', () => {
    const chart = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [{ day: '2026-12-03', value: 4 }],
    })
    expect(chart?.startLabel).toBe('12-01')
    expect(chart?.endLabel).toBe('12-07')
    expect(chart?.maxLabel).toBe('4')
    expect(chart?.zeroLabel).toBe('0')
    expect(chart?.points).toHaveLength(1)
    expect(chart!.points[0]?.x).toBeGreaterThan(chart!.plotLeft)
    expect(chart!.points[0]?.x).toBeLessThan(chart!.plotRight)
    expect(chart?.last.text).toBe('4')
    expect(chart?.last.anchor).toBe('start')
  })

  it('spaces several snapshots by date, not evenly, and draws the ideal line to zero', () => {
    const chart = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [
        { day: '2026-12-05', value: 1 },
        { day: '2026-12-01', value: 4 },
        { day: '2026-12-03', value: 2 },
      ],
    })
    expect(chart?.points.map((point) => point.day)).toEqual(['12-01', '12-03', '12-05'])
    expect(chart!.points[0]?.x).toBe(chart!.plotLeft)
    expect(chart!.points[0]!.x).toBeLessThan(chart!.points[1]!.x)
    expect(chart!.points[1]!.x).toBeLessThan(chart!.points[2]!.x)
    expect(chart!.points[2]!.x).toBeLessThan(chart!.plotRight)
    const gap = chart!.points[1]!.x - chart!.points[0]!.x
    expect(chart!.points[2]!.x - chart!.points[1]!.x).toBeCloseTo(gap, 5)
    expect(chart?.ideal.startsWith(`${chart.plotLeft},`)).toBe(true)
    expect(chart?.ideal.endsWith(`,${chart.plotBottom}`)).toBe(true)
    expect(chart?.last.text).toBe('1')
  })

  it('widens the axis when a snapshot falls outside the sprint dates', () => {
    const chart = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [
        { day: '2026-11-28', value: 6 },
        { day: '2026-12-08', value: 1 },
      ],
    })
    expect(chart?.startLabel).toBe('11-28')
    expect(chart?.endLabel).toBe('12-08')
    expect(chart!.points[0]?.x).toBe(chart!.plotLeft)
    expect(chart!.points[1]?.x).toBe(chart!.plotRight)
    expect(chart?.last.anchor).toBe('end')
  })

  it('keeps a single day and a zero value visible', () => {
    const oneDay = layoutBurndown({
      startsOn: '2026-12-03',
      endsOn: '2026-12-03',
      points: [{ day: '2026-12-03', value: 2 }],
    })
    expect(oneDay!.points[0]?.x).toBe((oneDay!.plotLeft + oneDay!.plotRight) / 2)

    const zero = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [{ day: '2026-12-02', value: 0 }],
    })
    expect(zero?.maxLabel).toBe('0')
    expect(zero!.points[0]?.y).toBe(zero!.plotBottom)

    const hours = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [{ day: '2026-12-03', value: 6.5 }],
    })
    expect(hours?.maxLabel).toBe('6.5')
    expect(hours?.points[0]?.label).toBe('6.5')
  })
})
