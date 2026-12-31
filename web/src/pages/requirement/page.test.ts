import type { QueryClient } from '@tanstack/vue-query'
import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const requirement = {
  id: '00000000-0000-0000-0000-000000000011',
  code: 'REQ-001',
  name: '退货',
  priority: 'medium',
  docPath: 'docs/1_需求/REQ-001.md',
  version: 'v1.0',
  phases: [{ phase: 'requirement', status: 'passed', rowVersion: 1, allowedActions: [] }],
  body: '# 顾客可以退货',
  bodyHtml: '<h1>顾客可以<strong>退货</strong></h1>',
  acceptance: '- 退货成功\n* 库存回滚',
  sortOrder: 0,
  source: 'meeting',
  raisedBy: '王店长',
  confirmedBy: '李四',
  confirmVia: '邮件',
  confirmedAt: '2026-11-28T00:00:00Z',
  currentPhase: 'development',
  bodyLocked: true,
  taskCount: 0,
  createdAt: '2026-11-28T00:00:00Z',
  updatedAt: '2026-11-28T00:00:00Z',
  children: [{ code: 'REQ-002', name: '退货补充', relation: 'supplement' }],
  revisions: [{ body: '旧正文', acceptance: '旧标准', at: '2026-11-27T00:00:00Z' }],
  deployments: [
    { environment: '测试环境', deployedAt: '2026-11-26T00:00:00Z', commit: 'abc1234' },
    { environment: '预发环境', deployedAt: '2026-11-27T00:00:00Z', commit: 'def5678' },
  ],
}

describe('requirement page', () => {
  it('reports against the current requirement without attaching pasted files to its own files tab', async () => {
    const uploads: string[] = []
    const reports: string[] = []
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'tester' })
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      if (url.pathname.endsWith('/versions')) return json({ items: [{ id: 'v', code: 'v1.0' }] })
      if (url.pathname.endsWith('/bugs') && init?.method === 'POST') {
        reports.push(String(init.body))
        return json({ id: 'new-bug', code: 'BUG-7' })
      }
      if (url.pathname.endsWith('/attachments') && init?.body instanceof FormData)
        uploads.push(String(init.body.get('objectId')))
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    document.body.appendChild(page.element)
    await vi.waitFor(() => expect(page.text()).toContain('提缺陷'))
    const hiddenPaste = new Event('paste', { cancelable: true })
    Object.defineProperty(hiddenPaste, 'clipboardData', {
      value: { files: [new File(['img'], 'hidden.png', { type: 'image/png' })] },
    })
    window.dispatchEvent(hiddenPaste)
    await flushPromises()
    expect(uploads).toEqual([])
    await page
      .findAll('[role="tab"]')
      .find((tab) => tab.text().includes('附件'))!
      .trigger('click')
    await page
      .findAll('button')
      .find((button) => button.text() === '提缺陷')!
      .trigger('click')
    await page.get('#bug-title').setValue('提交退货时白屏')
    await page.get('#bug-actual').trigger('paste', {
      clipboardData: { files: [new File(['img'], 'step.png', { type: 'image/png' })] },
    })
    await flushPromises()
    expect(uploads).toEqual([])
    await page.get('[data-testid="bug-save"]').trigger('click')
    await vi.waitFor(() => expect(uploads).toEqual(['new-bug']))
    expect(JSON.parse(reports[0]!)).toMatchObject({ version: 'v1.0', requirement: 'REQ-001' })
    page.unmount()
  })

  it('shows the body, acceptance lines, and the locked supplement', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.get('.md-body').text()).toContain('顾客可以退货'))
    expect(page.get('[data-stamp="pass"]').attributes('data-motion')).toBe('still')
    expect(page.find('[data-testid="pass-ripple"]').exists()).toBe(false)
    expect(page.get('.md-body').html()).toContain('<strong>退货</strong>')
    expect(page.get('.md-body').text()).not.toContain('#')
    expect(page.findAll('.req-acceptance li').map((item) => item.text())).toEqual([
      '退货成功',
      '库存回滚',
    ])
    expect(page.get('.req-acceptance').text()).not.toContain('- ')
    expect(page.find('[data-testid="children-empty"]').exists()).toBe(false)
    expect(page.get('[data-testid="links-empty"]').text()).toBe(
      '还没有产物。申请验收时填的产物链接会列在这里。',
    )
    expect(page.get('[data-testid="requirement-links"]').classes()).toContain('bg-white')
    const files = page.findAll('[role="tab"]').find((item) => item.text().includes('附件'))
    expect(files, 'files tab').toBeTruthy()
    await files?.trigger('click')
    const upload = page.get('[data-testid="attachment-upload"]')
    expect(upload.element.tagName).toBe('BUTTON')
    expect(upload.attributes('tabindex')).not.toBe('-1')
    document.body.appendChild(page.element)
    ;(upload.element as HTMLButtonElement).focus()
    expect(document.activeElement).toBe(upload.element)
    const edit = page.findAll('button').find((button) => button.text() === '编辑需求')
    await edit?.trigger('click')
    await vi.waitFor(() => expect(page.get('#req-body').text()).toContain('顾客可以退货'))
    expect(page.text()).toContain(
      '需求阶段已通过，正文和验收标准已锁定。要改内容，请登记补充或变更。',
    )
    const locked = page.get('[data-testid="requirement-locked"]')
    expect(locked.attributes('role')).toBeUndefined()
    expect(page.find('input[name="child-name"]').exists()).toBe(true)
    expect(page.text()).toContain('需求关已通过，正文和验收标准已锁定；要改内容，请登记补充或变更')
    expect(page.get('[data-testid="req-raised"]').text()).toContain('王店长')
    expect(page.get('[data-testid="req-confirmed-by"]').text()).toContain('李四')
    expect(page.get('[data-testid="req-via"]').text()).toContain('邮件')
    expect(page.get('[data-testid="req-confirmed-at"]').text()).toContain('2026-11-28')
    expect(page.get('[data-testid="req-registered-at"]').text()).toContain('2026-11-28')
    expect(page.text()).toContain('REQ-002')
    expect(page.find('[data-testid="revision"]').exists()).toBe(false)
    await page
      .findAll('[role="tab"]')
      .find((b) => b.text().includes('修改历史'))!
      .trigger('click')
    const revision = page.get('[data-testid="revision"]')
    expect(revision.text()).toContain('旧正文')
    expect(revision.text()).toContain('旧标准')
    expect(revision.text()).toContain('库存回滚')
    const deployed = page.get('[data-testid="req-deployed"]')
    const places = deployed.findAll('.block')
    expect(places).toHaveLength(2)
    expect(places[0]?.text()).toContain('测试环境')
    expect(places[0]?.text()).toContain('11-26')
    expect(places[0]?.text()).not.toContain('预发环境')
    expect(places[1]?.text()).toContain('预发环境')
    expect(places[1]?.text()).toContain('11-27')
    const body = page.get('#req-body')
    expect(body.attributes('aria-readonly')).toBe('true')
    expect(page.find('.body-editor').exists()).toBe(false)
    page.unmount()
  })

  it('stamps a phase when it changes to passed', async () => {
    let status = 'in_progress'
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/requirements/REQ-001')) {
        return json({
          ...requirement,
          phases: [{ phase: 'requirement', status, rowVersion: 1, allowedActions: [] }],
        })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.get('.md-body').text()).toContain('顾客可以退货'))
    expect(page.find('[data-stamp="pass"]').exists()).toBe(false)
    status = 'passed'
    const client = page.vm.$.appContext.provides.VUE_QUERY_CLIENT as QueryClient
    await client.invalidateQueries({ queryKey: ['projects', 'shop', 'requirement', 'REQ-001'] })
    await flushPromises()
    await vi.waitFor(() =>
      expect(page.get('[data-stamp="pass"]').attributes('data-motion')).toBe('pop'),
    )
    expect(page.find('[data-testid="pass-ripple"]').exists()).toBe(true)
    page.unmount()
  })
})

const member = {
  id: '00000000-0000-0000-0000-0000000000d1',
  kind: 'human',
  userId: '00000000-0000-0000-0000-0000000000d1',
  name: '开发',
  role: 'developer',
  status: 'active',
  email: 'dev@example.com',
}
const openRequirement = {
  ...requirement,
  currentPhase: 'requirement',
  bodyLocked: false,
  ownerId: '',
  source: '',
  raisedBy: '',
  confirmedBy: '',
  confirmVia: '',
  confirmedAt: '',
  children: [],
  revisions: [],
  phases: [
    {
      phase: 'requirement',
      status: 'in_progress',
      rowVersion: 4,
      allowedActions: ['skip', 'create_task', 'report_blocker'],
      blockerId: '00000000-0000-0000-0000-0000000000b1',
      blockerSummary: '等接口',
    },
    {
      phase: 'prototype',
      status: 'not_started',
      rowVersion: 1,
      allowedActions: ['start', 'force_start', 'skip'],
    },
  ],
}
const task = {
  id: '00000000-0000-0000-0000-0000000000t1',
  code: 'T1',
  name: '核对退货',
  phase: 'requirement',
  status: 'in_progress',
  doneWhen: '清单对上',
  priority: 3,
  rowVersion: 2,
  allowedActions: ['claim', 'release', 'complete', 'cancel'],
}

function workPage(url: URL, init?: RequestInit) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/members')) return json({ items: [member], total: 1 })
  if (url.pathname.endsWith('/versions')) {
    return json({
      items: [{ id: 'v', code: 'v1.0', scope: '', status: 'open', phases: [] }],
      total: 1,
    })
  }
  if (url.pathname.endsWith('/tasks') && init?.method !== 'POST')
    return json({ items: [task], total: 1 })
  if (url.pathname.endsWith('/requirements/REQ-001')) return json(openRequirement)
  if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
    return json({ ...openRequirement, code: 'REQ-002', name: '补充' })
  }
  return json({ items: [], total: 0 })
}

function posted(init?: RequestInit) {
  return typeof init?.body === 'string' ? init.body : ''
}

async function click(wrapper: Awaited<ReturnType<typeof mountApp>>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  expect(button, text).toBeTruthy()
  await button!.trigger('click')
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('requirement page operations', () => {
  it('does not rewrite an unchanged prototype, inactive owner or external evidence on a metadata edit', async () => {
    const confirmedAt = new Date(2026, 11, 24, 0, 15).toISOString()
    const row = {
      ...openRequirement,
      rowVersion: 7,
      body: '[原型](<https://example.com> "prototype")',
      ownerId: 'former-member',
      confirmedAt,
      businessConfirmedAt: confirmedAt,
    }
    const sent: unknown[] = []
    stubFetch((url, init) => {
      if (!url.pathname.endsWith('/requirements/REQ-001')) return workPage(url, init)
      if (init?.method === 'PATCH') sent.push(JSON.parse(posted(init)))
      return json(row)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('编辑需求'))
    await click(page, '编辑需求')
    await vi.waitFor(() => page.get('#req-due'))
    expect(page.get('#req-confirmed-at').element).toHaveProperty('value', '2026-12-24')
    await page.get('#req-due').setValue('2027-01-08')
    await page.get('#edit-requirement').trigger('submit')
    await flushPromises()
    expect(sent).toEqual([{ rowVersion: 7, dueOn: '2027-01-08' }])
    page.unmount()
  })

  it('only offers review and blocker actions granted for this stage', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/requirements/REQ-001'))
        return json({
          ...openRequirement,
          currentPhase: 'requirement',
          phases: [{ phase: 'requirement', status: 'in_progress', allowedActions: [] }],
        })
      if (url.pathname.endsWith('/tasks')) return json({ items: [], total: 0 })
      return workPage(url, init)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('编辑需求'))
    const actions = page.findAll('button').map((button) => button.text())
    expect(actions).not.toContain('申请验收')
    expect(actions).not.toContain('阻塞')
    page.unmount()
  })

  it('does not highlight the first phase again after all phases have finished', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/requirements/REQ-001')
        ? json({ ...requirement, currentPhase: '' })
        : workPage(url),
    )
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() =>
      expect(page.get('[data-testid="detail-aside"]').text()).toContain('已完成'),
    )
    expect(page.find('.step-on').exists()).toBe(false)
    page.unmount()
  })

  it('preserves a conflicting draft, then edits the current version on reopen', async () => {
    let saved = false
    stubFetch((url, init) => {
      if (!url.pathname.endsWith('/requirements/REQ-001')) return workPage(url, init)
      if (init?.method === 'PATCH') {
        saved = true
        return json({ error: { code: 'CONFLICT' } }, 409)
      }
      return json({
        ...openRequirement,
        name: saved ? '同事的修改' : '原需求',
        rowVersion: saved ? 2 : 1,
      })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('编辑需求'))
    await click(page, '编辑需求')
    await vi.waitFor(() => page.get('#req-name'))
    await page.get('#req-name').setValue('我的修改')
    await page.get('#edit-requirement').trigger('submit')
    await vi.waitFor(() => expect(page.text()).toContain('保留了你的修改'))
    expect(page.get('#req-name').element).toHaveProperty('value', '我的修改')
    expect(page.get('[form="edit-requirement"]').attributes('disabled')).toBeDefined()
    await page.get('[role="dialog"] .icon-close').trigger('click')
    await vi.waitFor(() => expect(page.find('#req-name').exists()).toBe(false))
    await click(page, '编辑需求')
    await vi.waitFor(() =>
      expect(page.get('#req-name').element).toHaveProperty('value', '同事的修改'),
    )
    expect(page.text()).not.toContain('保留了你的修改')
    page.unmount()
  })

  it('tells a business user the body is locked and hides the supplement form', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'business' })
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.get('.md-body').text()).toContain('顾客可以退货'))
    expect(page.text()).toContain(
      '需求阶段已通过，正文和验收标准已锁定。要改内容，在讨论里提出，由项目经理登记补充或变更。',
    )
    expect(page.get('[data-testid="requirement-locked"]').attributes('role')).toBeUndefined()
    expect(page.text()).not.toContain('请登记补充或变更。')
    expect(page.find('input[name="child-name"]').exists()).toBe(false)
    page.unmount()
  })

  it('distinguishes unknown requesters from pending confirmation and hides empty evidence', async () => {
    stubFetch((url) => workPage(url))
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.get('.md-body').text()).toContain('顾客可以退货'))
    expect(page.get('[data-testid="req-raised"]').text()).toContain('未记录')
    expect(page.get('[data-testid="detail-aside"]').text()).toContain('确认需求')
    expect(page.find('[data-testid="req-confirmed-by"]').exists()).toBe(false)
    expect(page.find('[data-testid="req-via"]').exists()).toBe(false)
    expect(page.find('[data-testid="req-confirmed-at"]').exists()).toBe(false)
    expect(page.get('[data-testid="req-registered-at"]').text()).toContain('2026-11-28')
    page.unmount()
  })

  it('shows loading, an error, and the empty discussion', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/requirements/REQ-001')
        ? new Promise<Response>(() => {})
        : workPage(url),
    )
    const loading = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/requirements/REQ-001')
        ? json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
        : workPage(url),
    )
    const failed = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url) => workPage(url))
    const data = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => data.get('#comment'))
    expect(data.get('[data-testid="discussion-empty"]').text()).toBe('还没有讨论。')
    expect(data.text()).toContain('讨论')
    expect(data.text()).not.toContain('请补充退货时限')
    data.unmount()
  })

  it('says there is no discussion on a closed project and hides the box', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return workPage(url)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.get('.md-body').text()).toContain('顾客可以退货'))
    const tab = page.findAll('[role="tab"]').find((item) => item.text().startsWith('讨论'))
    await tab?.trigger('click')
    await vi.waitFor(() =>
      expect(page.get('[data-testid="discussion-empty"]').text()).toBe('还没有讨论。'),
    )
    expect(page.text()).not.toContain('写一条')
    expect(page.find('#comment').exists()).toBe(false)
    page.unmount()
  })

  it('edits the requirement and runs every phase, task, blocker, and comment action', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      return workPage(url, init)
    })
    const wrapper = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(wrapper.text()).toContain('退货'))
    const edit = wrapper.findAll('button').find((button) => button.text() === '编辑需求')
    await edit?.trigger('click')
    await vi.waitFor(() => wrapper.get('#req-name'))

    await wrapper.get('#req-name').setValue('退货改名')
    await wrapper.get('#req-priority').setValue('high')
    await wrapper.get('#req-doc').setValue('docs/1_需求/REQ-001.md')
    await wrapper.get('#req-owner').setValue(member.userId)
    await wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    await click(wrapper, '开始')
    await flushPromises()
    await click(wrapper, '跳过')
    await vi.waitFor(() => wrapper.get('#reason'))
    await wrapper.get('#reason').setValue('这阶段不做')
    await wrapper.get('#reason-form').trigger('submit')
    await flushPromises()
    await click(wrapper, '强制放行')
    await vi.waitFor(() => wrapper.get('#reason'))
    await wrapper.get('#reason').setValue('先做原型')
    await wrapper.get('#reason-form').trigger('submit')
    await flushPromises()

    await click(wrapper, '阻塞')
    await vi.waitFor(() => wrapper.get('#block-summary'))
    await wrapper.get('#block-summary').setValue('等客户确认')
    await wrapper.get('#block-wait').setValue('王店长')
    await wrapper
      .get('#block-summary')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await click(wrapper, '解除阻塞')
    await flushPromises()

    await wrapper.get('#task-requirement').setValue('核对清单')
    await wrapper.get('#done-requirement').setValue('清单对上')
    await wrapper
      .get('#task-requirement')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await click(wrapper, '认领')
    await flushPromises()
    await click(wrapper, '释放')
    await flushPromises()
    await wrapper.get('#evidence-00000000-0000-0000-0000-0000000000t1').setValue('截图')
    await click(wrapper, '完成')
    await flushPromises()
    await click(wrapper, '取消')
    await vi.waitFor(() => wrapper.get('#reason'))
    await wrapper.get('#reason').setValue('不做了')
    await wrapper.get('#reason-form').trigger('submit')
    await flushPromises()

    await wrapper.get('#comment').setValue('请补充退货时限')
    await wrapper
      .get('#comment')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    const hit = (path: string, method = 'POST') =>
      calls.find((call) => call.method === method && call.path.endsWith(path))
    const saved = hit('/requirements/REQ-001', 'PATCH')
    expect(saved?.body).toContain('退货改名')
    expect(saved?.body).toContain(member.userId)
    expect(saved?.body).not.toContain('"pool"')
    expect(hit('/phases/prototype/start')?.body).toBe('{"rowVersion":1}')
    expect(hit('/phases/requirement/skip')?.body).toContain('这阶段不做')
    const forced = calls.filter((call) => call.path.endsWith('/phases/prototype/start'))
    expect(
      forced.some((call) => call.body.includes('"force":true') && call.body.includes('先做原型')),
    ).toBe(true)
    expect(hit('/blockers')?.body).toContain('等客户确认')
    expect(hit('/blockers/00000000-0000-0000-0000-0000000000b1/clear')).toBeTruthy()
    expect(hit('/requirements/REQ-001/tasks')?.body).toContain('核对清单')
    expect(hit('/tasks/00000000-0000-0000-0000-0000000000t1/claim')).toBeTruthy()
    expect(hit('/tasks/00000000-0000-0000-0000-0000000000t1/release')).toBeTruthy()
    expect(hit('/tasks/00000000-0000-0000-0000-0000000000t1/complete')?.body).toContain('截图')
    expect(hit('/tasks/00000000-0000-0000-0000-0000000000t1/cancel')?.body).toContain('不做了')
    expect(hit('/comments')?.body).toContain('请补充退货时限')
    expect(wrapper.findAll('button').some((item) => item.text() === '发送')).toBe(true)
    wrapper.unmount()
  })

  it('explains an empty supplement list and lists artifacts when a review has links', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/requirements/REQ-001')) {
        return json({ ...requirement, children: [], related: '', bodyLocked: true })
      }
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() =>
      expect(empty.get('[data-testid="children-empty"]').text()).toBe('还没有补充或变更。'),
    )
    expect(empty.get('[data-testid="links-empty"]').text()).toBe(
      '还没有产物。申请验收时填的产物链接会列在这里。',
    )
    expect(empty.find('input[name="child-name"]').exists()).toBe(true)
    empty.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/reviews')) {
        return json({
          items: [
            {
              id: 'r1',
              version: 'v1.0',
              phase: 'development',
              status: 'pending',
              items: [{ requirement: 'REQ-001', links: ['https://example.com/build'] }],
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      return json({ items: [], total: 0 })
    })
    const filled = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(filled.text()).toContain('REQ-002'))
    expect(filled.find('[data-testid="children-empty"]').exists()).toBe(false)
    expect(filled.find('[data-testid="links-empty"]').exists()).toBe(false)
    expect(filled.text()).toContain('https://example.com/build')
    filled.unmount()
  })

  it('collapses an empty phase and names an AI comment', async () => {
    const phases = [
      {
        phase: 'requirement',
        status: 'in_progress',
        rowVersion: 1,
        allowedActions: ['create_task'],
      },
      {
        phase: 'design',
        status: 'not_started',
        rowVersion: 1,
        allowedActions: ['create_task'],
      },
      {
        phase: 'prototype',
        status: 'not_started',
        rowVersion: 1,
        allowedActions: ['start'],
      },
    ]
    stubFetch((url) => {
      if (url.pathname.endsWith('/comments')) {
        return json({
          items: [
            {
              id: 'c1',
              authorName: '开发助手',
              authorKind: 'agent',
              ownerName: '林夏',
              body: '写好了',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/tasks')) return json({ items: [task], total: 1 })
      if (url.pathname.endsWith('/requirements/REQ-001')) {
        return json({ ...openRequirement, phases })
      }
      return workPage(url)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('核对退货'))
    expect(page.find('[data-testid="phase-empty-requirement"]').exists()).toBe(false)
    expect(page.find('#task-requirement').exists()).toBe(true)
    const design = page.get('[data-testid="phase-empty-design"]')
    expect(design.text()).toContain('方案：没有任务')
    expect(design.find('.rounded-lg').exists()).toBe(false)
    expect(page.find('#task-design').exists()).toBe(false)
    await page.get('[data-testid="phase-create-design"]').trigger('click')
    expect(page.find('#task-design').exists()).toBe(true)
    const prototype = page.get('[data-testid="phase-empty-prototype"]')
    expect(prototype.text()).toContain('原型：没有任务')
    expect(prototype.text()).toContain('开始')
    expect(prototype.find('[data-testid="phase-create-prototype"]').exists()).toBe(false)
    expect(page.text()).toContain('AI（开发助手·林夏）')
    page.unmount()
  })

  it('loads the next page of comments by offset', async () => {
    const seen: string[] = []
    stubFetch((url) => {
      if (url.pathname.endsWith('/comments') && !url.pathname.endsWith('/comments/')) {
        seen.push(url.search)
        const offset = url.searchParams.get('offset')
        if (url.searchParams.get('limit') !== '50') {
          return json({ error: { code: 'VALIDATION_FAILED', message: 'limit' } }, 422)
        }
        if (offset === '50') {
          return json({ items: [{ id: 'c2', authorName: '乙', body: '第二条' }], total: 51 })
        }
        return json({ items: [{ id: 'c1', authorName: '甲', body: '第一条' }], total: 51 })
      }
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('第一条'))
    await page
      .findAll('button')
      .find((button) => button.text() === '加载更多')
      ?.trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('第二条'))
    expect(page.text()).toContain('第一条')
    expect(seen.some((search) => search.includes('offset=50') && search.includes('limit=50'))).toBe(
      true,
    )
    expect(seen.every((search) => search.includes('limit=50'))).toBe(true)
    page.unmount()
  })

  it('requires an affected master document before registering a change', async () => {
    const bodies: { path: string; body: string }[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' || init?.method === 'PATCH') {
        bodies.push({ path: url.pathname, body: posted(init) })
      }
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        return json({ ...requirement, code: 'REQ-003', name: '退货变更' })
      }
      return url.pathname.endsWith('/requirements/REQ-001')
        ? json(requirement)
        : workPage(url, init)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('影响的主文档'))
    expect(page.text()).toContain('不影响')
    expect(page.text()).toContain('至少选一项；都不影响就勾“不影响”。')
    expect(page.text()).toContain('版本安排')
    const submit = page.findAll('button').find((item) => item.text() === '登记补充')
    expect(submit?.attributes('disabled')).toBeDefined()
    await page.get('input[name="child-name"]').setValue('退货变更')
    const form = page.get('input[name="child-name"]').element.closest('form')
    const relation = form?.querySelector('select')
    if (relation) {
      relation.value = 'change'
      relation.dispatchEvent(new Event('change'))
    }
    await flushPromises()
    expect(
      page
        .findAll('button')
        .find((item) => item.text() === '登记变更')
        ?.attributes('disabled'),
    ).toBeDefined()
    const none = page.get('[data-testid="affected-docs"]').findAll('input[type="checkbox"]').at(-1)
    await none?.setValue(true)
    expect(page.find('#child-place').exists()).toBe(false)
    await flushPromises()
    expect(
      page
        .findAll('button')
        .find((item) => item.text() === '登记变更')
        ?.attributes('disabled'),
    ).toBeUndefined()
    form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const created = bodies.find(
      (item) => item.path.endsWith('/requirements') && item.body.includes('退货变更'),
    )
    expect(created?.body).toContain('"affectedDocs":["none"]')
    expect(created?.body).toContain('"relation":"change"')
    expect(created?.body).toContain('"related":"REQ-001"')
    expect(created?.body).toContain('"pool":true')
    expect(bodies.some((item) => item.path.endsWith('/requirements/REQ-003'))).toBe(false)
    page.unmount()
  })

  it('treats a passed version as a requirement change and asks for a reason', async () => {
    const bodies: { path: string; body: string }[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' || init?.method === 'PATCH') {
        bodies.push({ path: url.pathname, body: posted(init) })
      }
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            {
              id: 'v',
              code: 'v1.0',
              scope: '',
              status: 'open',
              phases: [],
              requirementPassed: true,
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        return json({ ...requirement, code: 'REQ-004', name: '补充说明' })
      }
      return url.pathname.endsWith('/requirements/REQ-001')
        ? json(requirement)
        : workPage(url, init)
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() => expect(page.text()).toContain('版本安排'))
    await page.get('input[name="child-name"]').setValue('补充说明')
    const none = page.get('[data-testid="affected-docs"]').findAll('input[type="checkbox"]').at(-1)
    await none?.setValue(true)
    await page.get('input[name="child-place-schedule"][value="true"]').setValue(true)
    const place = page.get('#child-place')
    await place.setValue('v1.0')
    await flushPromises()
    expect(page.text()).toContain('原因')
    expect(
      page
        .findAll('button')
        .find((item) => item.text() === '登记补充')
        ?.attributes('disabled'),
    ).toBeDefined()
    await page.get('#child-reason').setValue('客户要求补一条')
    await flushPromises()
    expect(
      page
        .findAll('button')
        .find((item) => item.text() === '登记补充')
        ?.attributes('disabled'),
    ).toBeUndefined()
    page
      .get('input[name="child-name"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const created = bodies.find((item) => item.body.includes('补充说明'))
    expect(created?.body).toContain('"join":"change"')
    expect(created?.body).toContain('"reason":"客户要求补一条"')
    expect(created?.body).toContain('"version":"v1.0"')
    expect(created?.body).toContain('"relation":"supplement"')
    expect(created?.body).toContain('"related":"REQ-001"')
    page.unmount()
  })
})
