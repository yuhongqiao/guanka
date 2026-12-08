import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { i18n } from '@/i18n'
import { columnWidth, latinFits } from './timeline'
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

function stubWidth(wide: boolean) {
  const matchMedia = (query: string) => ({
    matches: wide,
    media: query,
    addEventListener() {},
    removeEventListener() {},
    dispatchEvent() {
      return false
    },
  })
  vi.stubGlobal('matchMedia', matchMedia)
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: matchMedia,
  })
}

function headers(wrapper: VueWrapper) {
  return wrapper.findAll('[role="columnheader"]').map((node) => node.text())
}

function milestone(code: string, name: string, date: string) {
  return {
    id: `00000000-0000-0000-0000-0000000000c${code.slice(1)}`,
    code,
    name,
    date,
    originalOn: date,
    status: 'open',
    rowVersion: 1,
    done: 0,
    linked: 0,
    ready: false,
    overdueDays: 0,
    tasks: [],
    changes: [],
  }
}

afterEach(() => {
  Reflect.deleteProperty(window, 'matchMedia')
  vi.unstubAllGlobals()
  i18n.global.locale.value = 'zh-CN'
})

describe('plan gantt', () => {
  it('paints weekends on the axis and keeps a wide plan to one row of elements', async () => {
    stubWidth(true)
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
    expect(css).toMatch(/\.plan-version select \{[^}]*width: auto;[^}]*max-width: 240px;/)
    expect(css).toMatch(/\.plan-guides \{[^}]*top: 0;[^}]*bottom: 0;/)
  })

  it('pins five columns until dates are opened, and names the edit button', async () => {
    stubWidth(true)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
    })
    await router.push('/')
    await router.isReady()
    const wrapper = mount(WbsGantt, {
      props: {
        project: 'shop',
        tasks: [task(1)],
        lines: [line],
        milestones: [
          milestone('M1', '到货', '2026-12-07'),
          milestone('M2', '开业', '2026-12-07'),
          milestone('M3', '复盘', '2027-01-04'),
        ],
        today: '2026-12-08',
        scale: 'day',
        canEdit: true,
      },
      global: { plugins: [i18n, router] },
    })
    expect(headers(wrapper)).toEqual(['WBS', '工作包', '负责人', '状态', '编辑'])
    const toggle = wrapper.get('[data-testid="plan-dates"]')
    expect(toggle.attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="plan-edit"]').attributes('aria-label')).toBe(
      '编辑 1.1 工作包1',
    )
    await toggle.trigger('click')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    expect(headers(wrapper)).toEqual([
      'WBS',
      '工作包',
      '负责人',
      '开始',
      '截止',
      '工作日',
      '前置',
      '状态',
      '编辑',
    ])
    const marks = wrapper.findAll('[data-testid="plan-mark"]')
    expect(marks[0]?.text()).toContain('M1')
    expect(marks[1]?.text()).not.toContain('M2')
    expect(marks[1]?.attributes('aria-label')).toBe('M2 开业 12-07')
    expect(marks[2]?.text()).toContain('M3')
    expect(wrapper.find('.plan-body [data-testid="plan-guide"]').exists()).toBe(true)
    expect(wrapper.find('.plan-scroll > .plan-guides').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the date columns on a narrow screen and hides the switch', async () => {
    stubWidth(false)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
    })
    await router.push('/')
    await router.isReady()
    const wrapper = mount(WbsGantt, {
      props: {
        project: 'shop',
        tasks: [task(1)],
        lines: [line],
        milestones: [milestone('M1', '到货', '2026-12-07')],
        today: '2026-12-08',
        scale: 'day',
        canEdit: true,
      },
      global: { plugins: [i18n, router] },
    })
    await nextTick()
    expect(wrapper.find('[data-testid="plan-dates"]').exists()).toBe(false)
    expect(headers(wrapper)).toEqual([
      'WBS',
      '工作包',
      '负责人',
      '开始',
      '截止',
      '工作日',
      '前置',
      '状态',
      '编辑',
    ])
    expect(wrapper.find('.plan-time').exists()).toBe(false)
    expect(wrapper.find('.plan-guide').exists()).toBe(false)
    const pinned = wrapper.findAll('[role="columnheader"].plan-sticky').map((node) => node.text())
    expect(pinned).toEqual(['WBS', '工作包'])
    wrapper.unmount()
  })

  it('renders the English status in a column wide enough for the words', async () => {
    stubWidth(true)
    i18n.global.locale.value = 'en'
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
    })
    await router.push('/')
    await router.isReady()
    const overdue = task(1)
    overdue.overdueDays = 4
    const wrapper = mount(WbsGantt, {
      props: {
        project: 'shop',
        tasks: [overdue],
        lines: [line],
        milestones: [],
        today: '2026-12-08',
        scale: 'day',
        canEdit: true,
      },
      global: { plugins: [i18n, router] },
    })
    const status = wrapper.get('[role="cell"][data-column="status"]')
    expect(status.text()).toContain('4 days overdue')
    expect(status.attributes('style')).toContain(`width: ${columnWidth.status}px`)
    expect(latinFits('4 days overdue', columnWidth.status)).toBe(true)
    await wrapper.get('[data-testid="plan-dates"]').trigger('click')
    const days = wrapper.get('[role="columnheader"][data-column="days"]')
    expect(days.text()).toBe('Workdays')
    expect(days.attributes('style')).toContain(`width: ${columnWidth.days}px`)
    expect(latinFits('Workdays', columnWidth.days)).toBe(true)
    wrapper.unmount()
  })
})
