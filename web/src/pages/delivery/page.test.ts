import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  myRole: 'manager',
}

const phases = ['requirement', 'prototype', 'design', 'development', 'testing', 'release'].map(
  (phase) => ({
    phase,
    plannedOn: phase === 'requirement' ? '2026-12-08' : '',
    baselineOn: phase === 'requirement' ? '2026-12-01' : '',
    adjusted: phase === 'requirement',
  }),
)

const version = {
  id: '00000000-0000-0000-0000-000000000020',
  code: 'v1.0',
  scope: '收银上线',
  status: 'open',
  phases,
  planChanges: 1,
  requirementCount: 1,
  releasedCount: 0,
  allowedActions: ['edit', 'close'],
}

const closed = { ...version, code: 'v0.9', status: 'closed', allowedActions: ['edit', 'reopen'] }

const list = {
  project: 'shop',
  projectName: '门店收银',
  version: 'v1.0',
  scope: '收银上线',
  status: 'open',
  phases,
  released: 0,
  inProgress: 1,
  skipped: 0,
  items: [
    {
      code: 'REQ-001',
      name: '结账',
      class: 'in_progress',
      phases: phases.map((phase) => ({
        phase: phase.phase,
        status: phase.phase === 'requirement' ? 'passed' : 'not_started',
        ...(phase.phase === 'requirement' ? { passedOn: '2026-11-20' } : {}),
      })),
      doneTasks: 1,
      evidence: ['完成依据'],
      links: ['https://example.com/commit/abc', 'javascript:alert(1)'],
      caseCount: 1,
      passed: 1,
      failed: 0,
      passRate: 100,
      openBugs: 1,
      deployments: [{ environment: '测试环境', purpose: 'test', at: '2026-12-01 08:00' }],
      backfill: '',
      boundaries: [
        {
          kind: 'dependency',
          text: '需要对方提供：测试商户号',
          deadline: '2026-12-31',
        },
      ],
    },
    {
      code: 'REQ-002',
      name: '退货',
      class: 'in_progress',
      phases: phases.map((phase) => ({ phase: phase.phase, status: 'not_started' })),
      doneTasks: 0,
      backfill: '补录：2026-11-22，代码已在仓库',
      evidence: [],
      links: [],
      caseCount: 0,
      passed: 0,
      failed: 0,
      passRate: 0,
      openBugs: 0,
      deployments: [],
      boundaries: [],
    },
  ],
}

const review = {
  id: '00000000-0000-0000-0000-000000000030',
  version: 'v1.0',
  phase: 'requirement',
  status: 'pending',
  selfCheck: '已自查',
  issues: '',
  deadline: '',
  applicantName: 'Ada',
  applicantKind: 'human',
  ownerName: '',
  createdAt: '2026-12-01T00:00:00Z',
  criteria: [],
  allowedActions: [],
  items: [],
  approvers: [],
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/plan-changes')) {
    return json({
      items: [
        {
          id: 'c1',
          phase: 'requirement',
          oldPlanned: '2026-12-01',
          newPlanned: '2026-12-08',
          reason: '排期后移',
          changedBy: 'Ada',
          createdAt: '2026-12-02T00:00:00Z',
        },
      ],
      total: 1,
    })
  }
  if (url.pathname.endsWith('/delivery')) {
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (url.searchParams.get('format') === 'html' && init?.method === 'GET') {
      return new Response('<html>交付清单</html>', { headers: { 'Content-Type': 'text/html' } })
    }
    if (url.searchParams.get('format') === 'csv') {
      return new Response('需求编号', { headers: { 'Content-Type': 'text/csv' } })
    }
    return json(list)
  }
  if (url.pathname.endsWith('/versions/v1.0') && init?.method === 'PATCH') {
    const body = typeof init.body === 'string' ? init.body : ''
    if (!body.includes('排期后移')) {
      return json({ error: { code: 'REASON_REQUIRED', message: 'reason' } }, 409)
    }
    return json(version)
  }
  if (url.pathname.endsWith('/versions')) {
    return json({ items: mode === 'data' ? [closed, version] : [], total: mode === 'data' ? 2 : 0 })
  }
  if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) return json(review)
  if (url.pathname.endsWith('/report')) {
    if (mode === 'error') return json({ error: { code: 'FORBIDDEN', message: 'no' } }, 403)
    return new Response('<html>甲方签字</html>', { headers: { 'Content-Type': 'text/html' } })
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  localStorage.removeItem('guanka.locale')
  i18n.global.locale.value = 'zh-CN'
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('delivery page', () => {
  it('shows loading, an error, and a prompt when there is no version', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      return new Promise<Response>(() => {})
    })
    const loading = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/versions/v1.0/delivery')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() => expect(empty.text()).toContain('先建一个版本'))
    expect(empty.find('a[href="/projects/shop/delivery"]').exists()).toBe(true)
    empty.unmount()
  })

  it('shows the list and exports html and csv', async () => {
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const link = wrapper.get('a[href="/projects/shop/requirements/REQ-001"]')
    expect(link.text()).toContain('REQ-001')
    expect(link.get('.req-name').text()).toBe('结账')
    expect(wrapper.text()).toContain('2026-11-20')
    expect(wrapper.text()).toContain('结账')
    expect(wrapper.text()).toContain('完成的任务 1')
    expect(wrapper.text()).toContain('补录：2026-11-22，代码已在仓库')
    expect(wrapper.text()).toContain('需求：计划 2026-12-08 · 实际 —（基线 2026-12-01）')
    expect(wrapper.text()).toContain('原型：计划 — · 实际 —')
    const baseline = wrapper.get('[data-testid="delivery-baseline"]')
    expect(baseline.text()).toContain('先打基线')
    expect(baseline.text()).toContain('需求说明 — · 原型 — · 开发方案 — · 测试方案 —')
    expect(
      wrapper
        .findAll('p')
        .find((item) => item.text() === '未关闭缺陷 1')
        ?.classes(),
    ).toContain('whitespace-nowrap')
    const deploy = wrapper.findAll('td').find((cell) => cell.text().includes('测试环境'))
    expect(deploy?.findAll('span').map((item) => item.classes())).toEqual([
      ['whitespace-nowrap'],
      ['whitespace-nowrap', 'text-muted'],
    ])
    expect(wrapper.text()).toContain('100%')
    expect(wrapper.text()).toContain('测试环境')
    expect(wrapper.text()).toContain('测试商户号')
    expect(wrapper.text()).toContain('2026-12-31')
    expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false)
    expect(wrapper.find('a[href="https://example.com/commit/abc"]').exists()).toBe(true)
    const asked = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(asked.some((url) => url.includes('/versions/v1.0/delivery'))).toBe(true)
    expect(asked.some((url) => url.includes('/versions/v0.9/delivery'))).toBe(false)

    await wrapper.get('[data-testid="delivery-print"]').trigger('click')
    await flushPromises()
    expect(open).toHaveBeenCalled()

    await wrapper.get('[data-testid="delivery-csv"]').trigger('click')
    await flushPromises()
    const files = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(files.some((url) => url.includes('format=csv'))).toBe(true)
    wrapper.unmount()
  })

  it('shows the delivery baseline name and date', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/delivery') && url.searchParams.get('format') !== 'html') {
        return json({
          ...list,
          baseline: {
            id: 'b2',
            name: 'v1.1',
            at: '2026-12-05T00:00:00Z',
            docs: [
              { kind: 'requirements', version: 0 },
              { kind: 'prototype', version: 1 },
              { kind: 'design', version: 1 },
            ],
          },
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="delivery-baseline"]').text()).toContain(
        '交付基线：v1.1（2026-12-05）',
      ),
    )
    expect(wrapper.get('[data-testid="delivery-baseline"]').text()).toContain(
      '需求说明 — · 原型 v1 · 开发方案 v1 · 测试方案 —',
    )
    i18n.global.locale.value = 'en'
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="delivery-baseline"]').text()).toContain(
        'Requirements — · Prototype v1 · Design v1 · Test plan —',
      ),
    )
    expect(wrapper.get('[data-testid="delivery-baseline"]').text()).not.toMatch(
      /需求说明|原型|开发方案|测试方案/,
    )
    expect(wrapper.text()).toContain(
      'Requirements: Planned 2026-12-08 · Actual — (baseline 2026-12-01)',
    )
    wrapper.unmount()
  })

  it('shows appended requirements, removals, leftovers, and the baseline line', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/delivery') && !url.searchParams.get('format')) {
        return json({
          ...list,
          items: [
            {
              ...list.items[0],
              appended: true,
              appendReason: '客户临时加的',
            },
            list.items[1],
          ],
          removed: [
            {
              code: 'REQ-009',
              name: '换货',
              to: '',
              reason: '放到下一版',
              at: '2026-12-02T00:00:00Z',
            },
          ],
          leftovers: {
            bugs: [{ code: 'BUG-1', name: '小票重叠' }],
            dependencies: [{ name: '收款接口' }],
            removed: [
              { code: 'REQ-009', name: '换货', to: '', reason: '放到下一版', at: '2026-12-02' },
            ],
            openRequirements: [
              { code: 'REQ-003', name: '会员价', phase: 'prototype', status: 'blocked' },
            ],
          },
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const baseline = wrapper.get('[data-testid="delivery-baseline"]')
    expect(baseline.text()).toContain('先打基线')
    expect(baseline.text()).toContain('需求说明 — · 原型 — · 开发方案 — · 测试方案 —')
    expect(wrapper.text()).toContain('追加')
    expect(wrapper.text()).toContain('客户临时加的')
    const removed = wrapper.get('[data-testid="delivery-removed"]')
    expect(removed.text()).toContain('本版本移出的需求')
    expect(removed.text()).toContain('REQ-009')
    expect(removed.text()).toContain('换货')
    expect(removed.text()).toContain('需求池')
    expect(removed.text()).toContain('放到下一版')
    expect(removed.text()).toContain('2026-12-02')
    const leftovers = wrapper.get('[data-testid="delivery-leftovers"]')
    expect(leftovers.text()).toContain('遗留')
    expect(leftovers.text()).toContain('小票重叠')
    expect(leftovers.text()).toContain('收款接口')
    expect(leftovers.text()).toContain('REQ-009')
    expect(leftovers.text()).toContain('还没做完的需求')
    expect(leftovers.text()).toContain('REQ-003')
    expect(leftovers.text()).toContain('会员价')
    expect(leftovers.text()).toContain('原型')
    expect(leftovers.text()).toContain('阻塞')
    expect(leftovers.text()).toContain('（原型 阻塞）')
    i18n.global.locale.value = 'en'
    await vi.waitFor(() => expect(leftovers.text()).toContain('(Prototype Blocked)'))
    expect(leftovers.text()).not.toContain('（')
    wrapper.unmount()
  })
})

describe('delivery boundary language', () => {
  it('writes the boundary in the interface language', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/delivery') && !url.searchParams.get('format')) {
        return json({
          ...list,
          items: [
            {
              ...list.items[0],
              boundaries: [
                {
                  kind: 'dependency',
                  text: '收款接口（北境银行，资料已到）。需要对方提供：测试商户号',
                  status: 'received',
                  name: '收款接口',
                  party: '北境银行',
                  needed: '测试商户号',
                  deadline: '2026-12-31',
                },
              ],
            },
          ],
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/delivery')
    await vi.waitFor(() => expect(wrapper.text()).toContain('需要对方提供：测试商户号'))
    i18n.global.locale.value = 'en'
    await vi.waitFor(() =>
      expect(wrapper.text()).toContain(
        '收款接口 (北境银行, Materials received). They need to provide: 测试商户号',
      ),
    )
    expect(wrapper.text()).not.toContain('需要对方提供')
    expect(wrapper.text()).not.toContain('资料已到')
    wrapper.unmount()
  })
})

describe('version plan changes', () => {
  it('asks for a reason and shows the history', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'PATCH' && typeof init.body === 'string') bodies.push(init.body)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    const card = wrapper.findAll('article').find((item) => item.text().includes('v1.0'))
    expect(card?.text()).toContain('计划调整过 1 次')
    expect(card?.text()).toContain('基线 2026-12-01')
    await card?.get('[data-testid="plan-history"]').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('排期后移'))

    const edit = card?.findAll('button').find((item) => item.text() === '编辑版本')
    await edit?.trigger('click')
    await wrapper.get('#version-reason').setValue('')
    const save = wrapper.findAll('button').find((item) => item.text() === '保存')
    await save?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('请填写理由'))

    await wrapper.get('#version-reason').setValue('排期后移')
    const again = wrapper.findAll('button').find((item) => item.text() === '保存')
    await again?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('排期后移'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('排期后移')) ?? '{}') as {
      reason?: string
      dates?: Record<string, string>
    }
    expect(sent.reason).toBe('排期后移')
    expect(sent.dates?.requirement).toBe('2026-12-08')
    wrapper.unmount()
  })

  it('lists a scope change and the sprints a close would end', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/plan-changes')) {
        return json({
          items: [
            {
              id: 'c2',
              kind: 'scope',
              action: 'add',
              phase: '',
              requirements: ['REQ-002'],
              fromVersion: '',
              toVersion: 'v1.0',
              reason: '客户要求加进来',
              changedBy: 'Ada',
              createdAt: '2026-12-03T00:00:00Z',
              oldPlanned: '',
              newPlanned: '',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            {
              ...version,
              activeSprints: [{ id: 's1', code: 'SP-1', openTasks: 0, openBugs: 0 }],
            },
          ],
          total: 1,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    await wrapper.get('[data-testid="plan-history"]').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('客户要求加进来'))
    expect(wrapper.text()).toContain('加入')
    expect(wrapper.text()).toContain('REQ-002')
    expect(wrapper.text()).toContain('需求池')
    expect(wrapper.text()).toContain('v1.0')
    expect(wrapper.text()).not.toContain('phase.')

    const edit = wrapper.findAll('button').find((item) => item.text() === '编辑版本')
    await edit?.trigger('click')
    const close = wrapper.findAll('button').find((item) => item.text() === '关闭')
    await close?.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('关闭版本 v1.0？')
    expect(wrapper.text()).toContain('将一起结束 v1.0 SP-1（未完成任务 0，未完成缺陷 0）')
    wrapper.unmount()
  })

  it('refuses to close until an unfinished requirement is moved', async () => {
    let moved = false
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' && typeof init.body === 'string') bodies.push(init.body)
      if (url.pathname.endsWith('/requirements/batch-move')) {
        moved = true
        return json({ items: [], total: 0 })
      }
      if (url.pathname.endsWith('/requirements')) {
        return json({
          items: moved
            ? []
            : [
                {
                  id: 'r1',
                  code: 'REQ-001',
                  name: '退货',
                  version: 'v1.0',
                  currentPhase: 'prototype',
                  phases: [{ phase: 'prototype', status: 'blocked' }],
                },
              ],
          total: moved ? 0 : 1,
        })
      }
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            {
              ...version,
              activeSprints: [{ id: 's1', code: 'SP-1', openTasks: 0, openBugs: 0 }],
            },
            { ...version, id: 'v2', code: 'v2.0', status: 'open' },
          ],
          total: 2,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    const edit = wrapper.findAll('button').find((item) => item.text() === '编辑版本')
    await edit?.trigger('click')
    const close = wrapper.findAll('button').find((item) => item.text() === '关闭')
    await close?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没做完的需求'))
    expect(wrapper.text()).toContain('REQ-001')
    expect(wrapper.text()).toContain('退货')
    expect(wrapper.text()).toContain('原型')
    expect(wrapper.text()).toContain('阻塞')
    expect(wrapper.text()).toContain('标不做')
    const confirm = wrapper.get('[data-testid="version-close-confirm"]')
    expect((confirm.element as HTMLButtonElement).disabled).toBe(true)
    const target = wrapper.get('[data-testid="version-move-target"]')
    expect(target.text()).toContain('不指定')
    expect(target.text()).toContain('v2.0')
    expect(target.text()).not.toContain('v1.0')
    expect(wrapper.text()).not.toContain('没有别的打开的版本')
    await target.setValue('v2.0')
    await wrapper.get('[data-testid="version-move-reason"]').setValue('改排到下一版')
    await flushPromises()
    const move = wrapper.get('[data-testid="version-move"]')
    expect(move.text()).toContain('移到 v2.0')
    await move.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('改排到下一版'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('改排到下一版')) ?? '{}') as {
      version?: string
      codes?: string[]
      reason?: string
    }
    expect(sent.version).toBe('v2.0')
    expect(sent.codes).toEqual(['REQ-001'])
    expect(sent.reason).toBe('改排到下一版')
    await vi.waitFor(() =>
      expect(
        (wrapper.get('[data-testid="version-close-confirm"]').element as HTMLButtonElement)
          .disabled,
      ).toBe(false),
    )
    wrapper.unmount()
  })

  it('puts the close dialog above the edit drawer and keeps the draft on cancel', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/versions/v1.0') && init?.method === 'PATCH') {
        bodies.push(String(init.body ?? ''))
        return json({ ...version, status: 'closed' })
      }
      if (url.pathname.endsWith('/versions')) return json({ items: [version], total: 1 })
      if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    const edit = wrapper.findAll('button').find((item) => item.text() === '编辑版本')
    await edit?.trigger('click')
    await wrapper.get('[id="scope-v1.0"]').setValue('改过的范围')
    const close = wrapper.findAll('button').find((item) => item.text() === '关闭')
    await close?.trigger('click')
    await flushPromises()
    const sheet = overlayPanel(wrapper.element, '编辑版本')
    const dialog = overlayPanel(wrapper.element, '关闭版本 v1.0？')
    expect(Number(dialog.dataset.overlayOrder)).toBeGreaterThan(Number(sheet.dataset.overlayOrder))
    expect(Number(dialog.style.zIndex)).toBeGreaterThan(Number(sheet.style.zIndex))
    const cancel = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '取消',
    )
    cancel?.click()
    await flushPromises()
    await vi.waitFor(() =>
      expect(
        [...wrapper.element.querySelectorAll('[data-overlay]')].some(
          (item) => item.getAttribute('aria-label') === '关闭版本 v1.0？',
        ),
      ).toBe(false),
    )
    expect(overlayPanel(wrapper.element, '编辑版本')).toBeTruthy()
    expect((wrapper.get('[id="scope-v1.0"]').element as HTMLTextAreaElement).value).toBe(
      '改过的范围',
    )
    expect(wrapper.text()).not.toContain('没有别的打开的版本')

    const again = wrapper.findAll('button').find((item) => item.text() === '关闭')
    await again?.trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(
        (wrapper.get('[data-testid="version-close-confirm"]').element as HTMLButtonElement)
          .disabled,
      ).toBe(false),
    )
    await wrapper.get('[data-testid="version-close-confirm"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.length).toBeGreaterThan(0))
    const sent = JSON.parse(bodies.at(-1) ?? '{}') as { status?: string; scope?: string }
    expect(sent.status).toBe('closed')
    expect(sent.scope).toBeUndefined()
    wrapper.unmount()
  })

  it('says to create a version when unfinished work has nowhere to move', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/versions')) return json({ items: [version], total: 1 })
      if (url.pathname.endsWith('/requirements')) {
        return json({
          items: [
            {
              id: 'r1',
              code: 'REQ-001',
              name: '退货',
              version: 'v1.0',
              currentPhase: 'prototype',
              phases: [{ phase: 'prototype', status: 'blocked' }],
            },
          ],
          total: 1,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    const edit = wrapper.findAll('button').find((item) => item.text() === '编辑版本')
    await edit?.trigger('click')
    const close = wrapper.findAll('button').find((item) => item.text() === '关闭')
    await close?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没做完的需求'))
    expect(wrapper.text()).toContain('没有别的打开的版本，先关掉这个对话框，点“建版本”建一个。')
    expect(wrapper.text()).toContain('标不做')
    expect(wrapper.find('[data-testid="version-move-target"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="version-move"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="version-move-reason"]').exists()).toBe(false)
    expect(readFileSync(resolve('src/pages/versions/i18n.ts'), 'utf8')).toContain(
      'There is no other open version. Close this dialog and use Create version first.',
    )
    wrapper.unmount()
  })

  it('says a direct registration came in new and a backlog move came from the pool', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/plan-changes')) {
        return json({
          items: [
            {
              id: 'c-new',
              kind: 'scope',
              action: 'add',
              phase: '',
              requirements: ['REQ-006'],
              fromKind: 'new',
              toVersion: 'v1.0',
              reason: '客户临时要退货',
              changedBy: 'Ada',
              createdAt: '2026-12-03T00:00:00Z',
              oldPlanned: '',
              newPlanned: '',
            },
            {
              id: 'c-pool',
              kind: 'scope',
              action: 'add',
              phase: '',
              requirements: ['REQ-007'],
              fromKind: 'pool',
              toVersion: 'v1.0',
              reason: '从池子排进来',
              changedBy: 'Ada',
              createdAt: '2026-12-03T00:00:00Z',
              oldPlanned: '',
              newPlanned: '',
            },
          ],
          total: 2,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    await wrapper.get('[data-testid="plan-history"]').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-006'))
    const lines = wrapper.findAll('li').map((item) => item.text())
    const fresh = lines.find((line) => line.includes('REQ-006'))
    const moved = lines.find((line) => line.includes('REQ-007'))
    expect(fresh).toContain('新登记')
    expect(fresh).not.toContain('需求池')
    expect(moved).toContain('需求池')
    expect(moved).not.toContain('新登记')
    wrapper.unmount()
  })
})

describe('review acceptance form', () => {
  it('opens a printable form and shows a permission error', async () => {
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('导出验收单'))
    expect(wrapper.text()).toContain('还没有附件')
    expect(wrapper.findAll('button[type="submit"]')).toHaveLength(0)
    await wrapper.get('[data-testid="review-export"]').trigger('click')
    await flushPromises()
    expect(open).toHaveBeenCalled()
    wrapper.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(failed.find('[data-testid="review-export"]').exists()).toBe(true))
    await failed.get('[data-testid="review-export"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(failed.text()).toContain('没有权限做这件事'))
    failed.unmount()
  })
})
