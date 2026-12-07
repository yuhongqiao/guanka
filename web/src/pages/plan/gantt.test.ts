import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { i18n } from '@/i18n'
import WbsGantt from './WbsGantt.vue'

type PlanTask = components['schemas']['PlanTask']

const line = {
  id: '00000000-0000-0000-0000-0000000000a1',
  name: '收银',
  color: 0,
  position: 1,
  progress: { done: 0, dueCount: 300, overdue: 0, percent: 0, total: 300 },
}

function task(index: number): PlanTask {
  return {
    id: `00000000-0000-0000-0000-${String(index).padStart(12, '0')}`,
    code: `T${index}`,
    ref: `v1/T${index}`,
    name: `工作包${index}`,
    phase: 'development',
    status: 'in_progress',
    line: '收银',
    lineId: line.id,
    wbs: `1.${index}`,
    startsOn: '2026-01-05',
    dueOn: '2026-07-03',
    workdays: 130,
    overdueDays: 0,
    conflicts: [],
    unfinished: [],
    predecessors: [],
    successors: [],
  }
}

describe('plan gantt', () => {
  it('paints weekends on the axis and keeps a wide plan to one row of elements', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
    })
    await router.push('/')
    await router.isReady()
    const tasks = Array.from({ length: 300 }, (_, index) => task(index + 1))
    const wrapper = mount(WbsGantt, {
      props: {
        project: 'shop',
        tasks,
        lines: [line],
        milestones: [],
        today: '2026-03-02',
        scale: 'week',
        canEdit: true,
      },
      global: { plugins: [i18n, router] },
    })
    const root = wrapper.get('[data-testid="plan-gantt"]')
    expect(root.attributes('data-scale')).toBe('week')
    expect(root.findAll('.plan-day-cell')).toHaveLength(0)
    expect(root.findAll('.plan-lane')).toHaveLength(301)
    expect(root.findAll('.plan-tick').length).toBeLessThan(80)
    expect(root.findAll('[data-testid="plan-tip"]')).toHaveLength(0)
    expect(root.element.querySelectorAll('*').length).toBeLessThan(300 * 20)
    const bar = root.get('[data-testid="plan-bar"]')
    expect(bar.attributes('style')).toContain('var(--plan-1)')
    await bar.trigger('focus')
    expect(root.findAll('[data-testid="plan-tip"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('keeps line colors and the narrow layout in the theme', () => {
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    for (const [name, color] of [
      ['--plan-1', '#257de0'],
      ['--plan-2', '#00a888'],
      ['--plan-3', '#6a4ce2'],
      ['--plan-4', '#b88200'],
      ['--plan-5', '#0a8fb8'],
      ['--plan-6', '#86890a'],
      ['--plan-7', '#a855c7'],
      ['--plan-8', '#a3620b'],
    ] as const) {
      expect(css).toContain(`${name}: ${color}`)
    }
    expect(css).toContain('--plan-overdue: #dc2626')
    expect(css).toMatch(/\.plan-row \{[^}]*width: max-content;/)
    expect(css).toMatch(/\.plan-head \{[^}]*position: sticky;\s*top: 0;/)
    expect(css).toMatch(/@media \(max-width: 767px\) \{[^}]*\.plan-time \{\s*display: none;\s*\}/)
  })
})
