import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { confirmRequest } from '@/lib/confirm'
import { confirmButton, json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const version = {
  id: '00000000-0000-0000-0000-000000000020',
  code: 'v1',
  scope: '第一版',
  status: 'open',
  phases: [],
}
const lineA = '00000000-0000-0000-0000-0000000000a1'
const lineB = '00000000-0000-0000-0000-0000000000a2'
const taskA = '00000000-0000-0000-0000-0000000000b1'
const taskB = '00000000-0000-0000-0000-0000000000b2'
const taskC = '00000000-0000-0000-0000-0000000000b3'
const taskD = '00000000-0000-0000-0000-0000000000b4'
const mileA = '00000000-0000-0000-0000-0000000000c1'
const mileB = '00000000-0000-0000-0000-0000000000c2'
const person = '00000000-0000-0000-0000-0000000000d1'

function progress(extra: Record<string, unknown> = {}) {
  return { done: 0, dueCount: 0, overdue: 0, percent: 0, total: 0, ...extra }
}

function planTask(extra: Record<string, unknown>) {
  return {
    code: 'T1',
    ref: 'v1/T1',
    phase: 'development',
    status: 'not_started',
    overdueDays: 0,
    workdays: 0,
    conflicts: [],
    unfinished: [],
    predecessors: [],
    successors: [],
    ...extra,
  }
}

const plan = {
  allowedActions: ['edit', 'reach', 'manage'],
  version: 'v1',
  today: '2026-12-07',
  workdayRule: '周一到周五',
  unscheduled: 3,
  people: [{ id: person, name: '林夏' }],
  progress: progress({
    done: 1,
    total: 3,
    percent: 33,
    overdue: 1,
    start: '2026-12-01',
    end: '2026-12-20',
  }),
  lines: [
    {
      id: lineA,
      name: '收银',
      color: 0,
      position: 1,
      progress: progress({
        done: 1,
        total: 2,
        percent: 50,
        overdue: 1,
        start: '2026-12-07',
        end: '2026-12-11',
      }),
    },
    {
      id: lineB,
      name: '后端',
      color: 1,
      position: 2,
      progress: progress({ done: 0, total: 1, start: '2026-12-08', end: '2026-12-12' }),
    },
  ],
  tasks: [
    planTask({
      id: taskA,
      code: 'T1',
      ref: 'v1/T1',
      name: '结账',
      status: 'in_progress',
      line: '收银',
      lineId: lineA,
      wbs: '1.1',
      assignee: '林夏',
      startsOn: '2026-12-07',
      dueOn: '2026-12-11',
      workdays: 5,
      conflicts: ['和 1.2 的日期叠在一起'],
    }),
    planTask({
      id: taskB,
      code: 'T2',
      ref: 'v1/T2',
      name: '找零',
      line: '收银',
      lineId: lineA,
      wbs: '1.2',
      startsOn: '2026-12-08',
      dueOn: '2026-12-09',
      workdays: 2,
      overdueDays: 4,
      unfinished: ['前置 1.1 还没完成'],
      predecessors: [
        {
          id: taskA,
          ref: 'v1/T1',
          wbs: '1.1',
          name: '结账',
          status: 'in_progress',
          kind: 'fs',
        },
      ],
    }),
    planTask({
      id: taskC,
      code: 'T3',
      ref: 'v1/T3',
      name: '接口',
      status: 'pending_review',
      line: '后端',
      lineId: lineB,
      wbs: '2.1',
      startsOn: '2026-12-08',
      dueOn: '2026-12-12',
      workdays: 5,
      predecessors: [
        { id: taskA, ref: 'v1/T1', wbs: '1.1', name: '结账', status: 'in_progress', kind: 'ss' },
      ],
    }),
    planTask({
      id: taskD,
      code: 'T9',
      ref: 'v1/T9',
      name: '散页',
    }),
  ],
  milestones: [
    {
      id: mileA,
      code: 'M1',
      name: '功能冻结',
      date: '2026-12-20',
      originalOn: '2026-12-11',
      status: 'open',
      overdueDays: 0,
      linked: 2,
      done: 1,
      ready: false,
      rowVersion: 4,
      ownerId: person,
      criteria: '主路径能走通',
      tasks: [],
      changes: [
        {
          id: '00000000-0000-0000-0000-0000000000e1',
          kind: 'milestone',
          phase: '',
          oldPlanned: '2026-12-11',
          newPlanned: '2026-12-12',
          reason: '联调顺延',
          changedBy: '林夏',
          createdAt: '2026-12-06T01:00:00Z',
        },
      ],
    },
    {
      id: mileB,
      code: 'M2',
      name: '试营业',
      date: '2026-12-01',
      originalOn: '2026-12-01',
      status: 'reached',
      reachedOn: '2026-12-02',
      overdueDays: 0,
      linked: 0,
      done: 0,
      ready: true,
      rowVersion: 2,
      tasks: [],
      changes: [],
    },
  ],
}

const emptyPlan = {
  ...plan,
  lines: [],
  tasks: [],
  milestones: [],
  unscheduled: 0,
  progress: progress(),
}

function shell(url: URL) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/versions')) return json({ items: [version], total: 1 })
  return null
}

function planResponse(mode: 'data' | 'empty' | 'quiet' | 'manage') {
  if (mode === 'empty') return emptyPlan
  if (mode === 'quiet') return { ...emptyPlan, allowedActions: [] }
  if (mode === 'manage') return { ...plan, allowedActions: ['manage'] }
  return plan
}

function page(
  url: URL,
  init: RequestInit | undefined,
  mode: 'hang' | 'error' | 'empty' | 'quiet' | 'data' | 'manage',
  writes: { method: string; path: string; body: string }[],
  cycle: { on: boolean },
) {
  const found = shell(url)
  if (found) return found
  if (url.pathname.endsWith('/plan-export')) {
    return json({ filename: 'shop-v1.csv', body: 'wbs,name\n' })
  }
  if (url.pathname.endsWith('/plan')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    return json(planResponse(mode))
  }
  const method = init?.method ?? 'GET'
  const body = typeof init?.body === 'string' ? init.body : ''
  if (method !== 'GET') writes.push({ method, path: url.pathname, body })
  if (method === 'PATCH' && url.pathname.includes('/tasks/')) {
    if (cycle.on) {
      return json({ error: { code: 'PLAN_CYCLE', message: '1.1 → 1.2 → 1.1' } }, 409)
    }
    return json({ id: taskA, conflicts: ['保存后的冲突'], unfinished: ['保存后的前置'] })
  }
  if (url.pathname.includes('/milestones/') && url.pathname.endsWith('/reach')) {
    return json({ ...plan.milestones[0], reachedOn: '2026-12-07', ready: true, rowVersion: 5 })
  }
  if (url.pathname.endsWith('/unreach')) {
    return json({ ...plan.milestones[1], reachedOn: '', status: 'open', rowVersion: 3 })
  }
  if (method === 'DELETE') return json({})
  if (method === 'POST' && url.pathname.endsWith('/milestones')) {
    return json({
      ...plan.milestones[0],
      id: mileA,
      code: 'M3',
      name: '开业',
      changes: [],
      rowVersion: 1,
    })
  }
  if (method === 'PATCH' && url.pathname.includes('/milestones/')) {
    return json({ ...plan.milestones[0], rowVersion: 5 })
  }
  if (url.pathname.includes('/plan-lines')) return json({ id: lineA, name: '收银', position: 1 })
  return json({ items: [], total: 0 })
}

async function click(root: ParentNode, text: string) {
  const button = [...root.querySelectorAll('button')].find((item) =>
    item.textContent?.includes(text),
  )
  expect(button, text).toBeTruthy()
  if (button instanceof HTMLElement) button.click()
  await flushPromises()
}

afterEach(() => {
  confirmRequest.value?.resolve(false)
  confirmRequest.value = null
  vi.unstubAllGlobals()
  localStorage.removeItem('guanka.locale')
  i18n.global.locale.value = 'zh-CN'
})

describe('plan page', () => {
  it('shows loading, an error, an empty plan, and a plan', async () => {
    const writes: { method: string; path: string; body: string }[] = []
    const cycle = { on: false }
    stubFetch((url, init) => page(url, init, 'hang', writes, cycle))
    const loading = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error', writes, cycle))
    const failed = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    expect(failed.text()).toContain('重试')
    failed.unmount()

    stubFetch((url, init) => page(url, init, 'empty', writes, cycle))
    const empty = await mountApp('/projects/shop/plan')
    await vi.waitFor(() =>
      expect(empty.text()).toContain('把工作分解表导进来，或者让 AI 通过 MCP 排计划。'),
    )
    expect(empty.text()).toContain('导入工作分解表')
    expect(empty.text()).toContain('新建主线')
    expect(empty.text()).toContain('导出 CSV')
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'quiet', writes, cycle))
    const quiet = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(quiet.text()).toContain('进度计划是空的'))
    expect(quiet.text()).not.toContain('导入工作分解表')
    expect(quiet.text()).not.toContain('新建主线')
    expect(quiet.text()).not.toContain('新建里程碑')
    expect(quiet.text()).toContain('导出 CSV')
    quiet.unmount()

    stubFetch((url, init) => page(url, init, 'data', writes, cycle))
    const data = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(data.text()).toContain('1.1'))
    expect(data.get('a[href="/projects/shop/plan"]').text()).toContain('进度计划')
    expect(data.text()).toContain('导入工作分解表')
    expect(data.text()).toContain('新建里程碑')
    expect(data.text()).toContain('管理主线')
    expect(data.text()).toContain('导出 CSV')
    expect(data.text()).toContain('功能冻结')
    expect(data.text()).toContain('还有 13 天')
    expect(data.text()).toContain('关联任务 1/2')
    expect(data.text()).toContain('收银')
    expect(data.text()).toContain('完成 1/2')
    expect(data.find('[aria-label="到今天应完成"]').exists()).toBe(true)
    expect(data.text()).toContain('逾期 4 天')
    expect(data.get('label.plan-version').text()).toContain('版本')
    expect(data.find('label.plan-version select').exists()).toBe(true)
    await click(data.element, '显示日期和前置')
    expect(data.text()).toContain('1.1 FS')
    expect(data.find('[aria-label="折叠 收银"]').exists()).toBe(true)
    expect(data.get('a[href="/projects/shop/tasks?version=v1"]').text()).toContain(
      '还有 3 条任务没排进计划',
    )
    expect(data.findAll('[data-testid="plan-edit"]').length).toBeGreaterThan(0)
    const bar = data.get('[data-testid="plan-bar"]')
    expect(bar.attributes('style')).toContain('var(--plan-1)')
    expect(bar.attributes('style')).not.toContain('#257de0')
    data.unmount()

    stubFetch((url, init) => page(url, init, 'manage', writes, cycle))
    const readonly = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(readonly.text()).toContain('1.1'))
    expect(readonly.text()).not.toContain('导入工作分解表')
    expect(readonly.text()).not.toContain('新建里程碑')
    expect(readonly.text()).toContain('管理主线')
    expect(readonly.text()).toContain('导出 CSV')
    expect(readonly.find('[data-testid="plan-edit"]').exists()).toBe(false)
    readonly.unmount()
  })

  it('saves a plan edit, shows the conflict, and shows a cycle', async () => {
    const writes: { method: string; path: string; body: string }[] = []
    const cycle = { on: false }
    stubFetch((url, init) => page(url, init, 'data', writes, cycle))
    const wrapper = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(wrapper.text()).toContain('结账'))
    const edit = wrapper.findAll('[data-testid="plan-edit"]')[0]
    expect(edit).toBeTruthy()
    await edit?.trigger('click')
    await flushPromises()
    const drawer = overlayPanel(wrapper.element, '改计划：1.1 结账')
    expect(drawer.textContent).toContain('和 1.2 的日期叠在一起')
    await click(drawer, '加一条前置')
    expect(drawer.textContent).toContain('v1/T9 散页')
    const due = drawer.querySelector('#plan-due')
    expect(due).toBeTruthy()
    if (due instanceof HTMLInputElement) {
      due.value = '2026-12-18'
      due.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(drawer, '保存计划')
    await vi.waitFor(() =>
      expect(drawer.querySelector('[data-testid="plan-saved-conflict"]')).toBeTruthy(),
    )
    expect(drawer.textContent).toContain('保存后的冲突')
    expect(drawer.textContent).toContain('保存后的前置')
    expect(drawer.textContent).not.toContain('和 1.2 的日期叠在一起')
    const saved = writes.find((item) => item.method === 'PATCH' && item.path.includes('/tasks/'))
    const body = JSON.parse(saved?.body ?? '{}') as {
      dueOn?: string
      line?: string
      predecessors?: string[]
    }
    expect(body.dueOn).toBe('2026-12-18')
    expect(body.line).toBe('收银')
    expect(body.predecessors).toEqual([])
    expect(overlayPanel(wrapper.element, '改计划：1.1 结账')).toBeTruthy()

    cycle.on = true
    await click(drawer, '保存计划')
    await vi.waitFor(() => expect(drawer.textContent).toContain('这些前置成环了：1.1 → 1.2 → 1.1'))
    expect(overlayPanel(wrapper.element, '改计划：1.1 结账')).toBeTruthy()
    wrapper.unmount()
  })

  it('names the remove-predecessor button for that row', async () => {
    stubFetch((url, init) => page(url, init, 'data', [], { on: false }))
    const wrapper = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(wrapper.text()).toContain('找零'))
    const edit = wrapper.findAll('[data-testid="plan-edit"]')[1]
    expect(edit).toBeTruthy()
    await edit?.trigger('click')
    await flushPromises()
    const drawer = overlayPanel(wrapper.element, '改计划：1.2 找零')
    const named = drawer.querySelector('button[aria-label="去掉前置 1.1"]')
    expect(named).toBeTruthy()
    expect(named?.getAttribute('title')).toBe('去掉前置 1.1')
    expect(named?.textContent?.trim()).toBe('')
    expect(named?.querySelector('svg')).toBeTruthy()
    await click(drawer, '加一条前置')
    const empty = drawer.querySelector('button[aria-label="去掉这一行"]')
    expect(empty).toBeTruthy()
    expect(empty?.getAttribute('title')).toBe('去掉这一行')
    const blank = [...drawer.querySelectorAll('select')].find((item) => {
      if (!(item instanceof HTMLSelectElement) || item.value !== '') return false
      return [...item.options].some((option) => option.value === 'v1/T9')
    })
    expect(blank).toBeTruthy()
    if (blank instanceof HTMLSelectElement) {
      blank.value = 'v1/T9'
      blank.dispatchEvent(new Event('change', { bubbles: true }))
    }
    await flushPromises()
    const code = drawer.querySelector('button[aria-label="去掉前置 v1/T9"]')
    expect(code).toBeTruthy()
    expect(code?.getAttribute('title')).toBe('去掉前置 v1/T9')
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    const english = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(english.text()).toContain('找零'))
    await english.findAll('[data-testid="plan-edit"]')[1]?.trigger('click')
    await flushPromises()
    const panel = overlayPanel(english.element, 'Edit plan: 1.2 找零')
    expect(panel.querySelector('button[aria-label="Remove predecessor 1.1"]')).toBeTruthy()
    await click(panel, 'Add a predecessor')
    expect(panel.querySelector('button[aria-label="Remove this row"]')).toBeTruthy()
    english.unmount()
  })

  it('renames, moves, creates, and deletes a line', async () => {
    const writes: { method: string; path: string; body: string }[] = []
    const cycle = { on: false }
    stubFetch((url, init) => page(url, init, 'data', writes, cycle))
    const wrapper = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(wrapper.text()).toContain('管理主线'))
    await click(wrapper.element, '管理主线')
    const dialog = overlayPanel(wrapper.element, '管理主线')
    const name = dialog.querySelector(`#line-name-${lineB}`)
    expect(name).toBeTruthy()
    if (name instanceof HTMLInputElement) {
      name.value = '结算'
      name.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    const saveName = [...dialog.querySelectorAll('button')].filter(
      (item) => item.textContent?.trim() === '保存名称',
    )
    if (saveName[1] instanceof HTMLElement) saveName[1].click()
    await flushPromises()
    await vi.waitFor(() => expect(writes.some((item) => item.body.includes('结算'))).toBe(true))
    const up = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '上移' && !item.hasAttribute('disabled'),
    )
    if (up instanceof HTMLElement) up.click()
    await flushPromises()
    await vi.waitFor(() =>
      expect(
        writes.some((item) => item.method === 'PATCH' && item.body.includes('"first":true')),
      ).toBe(true),
    )
    const created = dialog.querySelector('#line-new')
    if (created instanceof HTMLInputElement) {
      created.value = '对账'
      created.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(dialog, '新建这条主线')
    await vi.waitFor(() =>
      expect(writes.some((item) => item.method === 'POST' && item.body.includes('对账'))).toBe(
        true,
      ),
    )
    await click(dialog, '删除主线')
    expect(document.body.textContent).toContain('里面的 2 个任务会变成未分主线')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(writes.some((item) => item.method === 'DELETE' && item.path.includes(lineA))).toBe(
        true,
      ),
    )
    expect(overlayPanel(wrapper.element, '管理主线')).toBeTruthy()
    wrapper.unmount()
  })

  it('requires a reason to change a milestone date, a note to reach it, and a reason to undo', async () => {
    const writes: { method: string; path: string; body: string }[] = []
    const cycle = { on: false }
    stubFetch((url, init) => page(url, init, 'data', writes, cycle))
    const wrapper = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(wrapper.text()).toContain('功能冻结'))
    await click(wrapper.element, '功能冻结')
    const drawer = overlayPanel(wrapper.element, 'M1 功能冻结')
    expect(drawer.textContent).toContain('12-11')
    expect(drawer.textContent).toContain('12-12')
    expect(drawer.textContent).toContain('联调顺延')
    expect(drawer.textContent).toContain('林夏')
    const date = drawer.querySelector('#milestone-date')
    if (date instanceof HTMLInputElement) {
      date.value = '2026-12-21'
      date.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(drawer, '保存里程碑')
    expect(drawer.querySelector('[data-testid="plan-hint"]')?.textContent).toContain(
      '日期改了，要写原因',
    )
    expect(writes.some((item) => item.path.includes('/milestones/'))).toBe(false)

    const reason = drawer.querySelector('#milestone-reason')
    if (reason instanceof HTMLTextAreaElement) {
      reason.value = '联调再顺一天'
      reason.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(drawer, '保存里程碑')
    await vi.waitFor(() =>
      expect(
        writes.some((item) => item.method === 'PATCH' && item.body.includes('联调再顺一天')),
      ).toBe(true),
    )

    await click(drawer, '标为已达成')
    expect(drawer.querySelector('[data-testid="plan-hint"]')?.textContent).toContain(
      '关联任务还没做完，要写说明',
    )
    expect(writes.some((item) => item.path.endsWith('/reach'))).toBe(false)
    const note = drawer.querySelector('#milestone-note')
    if (note instanceof HTMLTextAreaElement) {
      note.value = '还差一条对账'
      note.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(drawer, '标为已达成')
    await vi.waitFor(() => expect(writes.some((item) => item.path.endsWith('/reach'))).toBe(true))
    const reach = writes.find((item) => item.path.endsWith('/reach'))
    expect(JSON.parse(reach?.body ?? '{}')).toMatchObject({
      note: '还差一条对账',
      date: '2026-12-07',
    })
    wrapper.unmount()

    writes.length = 0
    const again = await mountApp('/projects/shop/plan')
    await vi.waitFor(() => expect(again.text()).toContain('试营业'))
    const reached = [...again.element.querySelectorAll('button')].find((item) =>
      item.textContent?.includes('M2'),
    )
    reached?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    const undoDrawer = overlayPanel(again.element, 'M2 试营业')
    await click(undoDrawer, '撤销达成')
    expect(undoDrawer.querySelector('[data-testid="plan-hint"]')?.textContent).toContain(
      '撤销达成要写理由',
    )
    expect(writes.some((item) => item.path.endsWith('/unreach'))).toBe(false)
    const undo = undoDrawer.querySelector('#milestone-undo')
    if (undo instanceof HTMLTextAreaElement) {
      undo.value = '日期记错了'
      undo.dispatchEvent(new Event('input', { bubbles: true }))
    }
    await flushPromises()
    await click(undoDrawer, '撤销达成')
    await vi.waitFor(() => expect(writes.some((item) => item.path.endsWith('/unreach'))).toBe(true))
    await click(undoDrawer, '删除里程碑')
    expect(document.body.textContent).toContain('删除后看板上也不再显示它。')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(writes.some((item) => item.method === 'DELETE' && item.path.includes(mileB))).toBe(
        true,
      ),
    )
    again.unmount()
  })
})
