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
    expect(chart?.showMax).toBe(true)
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
    expect(zero?.showMax).toBe(false)
    expect(zero!.points[0]?.y).toBe(zero!.plotBottom)

    const hours = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [{ day: '2026-12-03', value: 6.5 }],
    })
    expect(hours?.maxLabel).toBe('6.5')
    expect(hours?.points[0]?.label).toBe('6.5')
    expect(hours?.showMax).toBe(true)
  })

  it('spreads both ends inside a wide chart and keeps the last value inside', () => {
    const input = {
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [
        { day: '2026-12-01', value: 4 },
        { day: '2026-12-07', value: 1 },
      ],
    }
    const narrow = layoutBurndown({ ...input, width: 360 })
    const wide = layoutBurndown({ ...input, width: 800 })
    for (const [chart, width] of [
      [narrow, 360],
      [wide, 800],
    ] as const) {
      expect(chart?.viewBox).toBe(`0 0 ${width} 160`)
      expect(chart!.points[0]!.x).toBeGreaterThanOrEqual(0)
      expect(chart!.points[0]!.x).toBeLessThan(chart!.points[1]!.x)
      expect(chart!.points[1]!.x).toBeLessThan(width)
      expect(chart?.last.anchor).toBe('end')
      expect(chart!.last.x).toBeGreaterThanOrEqual(0)
      expect(chart!.last.x).toBeLessThanOrEqual(chart!.points[1]!.x)
      expect(chart!.last.x).toBeLessThan(width)
    }
    expect(narrow!.points[1]!.x).toBeLessThan(wide!.points[1]!.x)
    expect(narrow!.plotLeft).toBe(wide!.plotLeft)

    const middle = layoutBurndown({
      width: 800,
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [{ day: '2026-12-03', value: 4 }],
    })
    expect(middle?.last.anchor).toBe('start')
    expect(middle!.last.x).toBeGreaterThan(middle!.points[0]!.x)
    expect(middle!.last.x).toBeLessThan(800)
  })

  it('marks one zero on the axis when every value is zero and both labels when it is not', () => {
    const flat = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [
        { day: '2026-12-01', value: 0 },
        { day: '2026-12-04', value: 0 },
      ],
    })
    expect(flat?.maxLabel).toBe('0')
    expect(flat?.zeroLabel).toBe('0')
    expect(flat?.showMax).toBe(false)

    const normal = layoutBurndown({
      startsOn: '2026-12-01',
      endsOn: '2026-12-07',
      points: [
        { day: '2026-12-01', value: 4 },
        { day: '2026-12-03', value: 2 },
      ],
    })
    expect(normal?.showMax).toBe(true)
    expect(normal?.maxLabel).toBe('4')
    expect(normal?.zeroLabel).toBe('0')
  })
})
