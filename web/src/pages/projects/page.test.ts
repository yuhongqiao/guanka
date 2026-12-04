import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'
import projectText from './i18n'

const dept = '00000000-0000-0000-0000-0000000000d1'
const shop = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  status: 'active',
  ownerId: me.id,
  ownerName: '林夏',
  departmentId: dept,
  departmentName: '门店部',
  summary: '晚班也能结账',
  startsOn: '2026-01-01',
  endsOn: '2026-06-01',
  currentVersion: 'v1.0',
  currentPhase: 'prototype',
  health: 'red',
  healthReasons: ['severity_1', 'waiting_dependency', 'dependency_due_soon'],
  myTodoCount: 3,
  myRole: 'manager',
  allowedActions: ['edit'],
}

function list() {
  return { items: [shop], total: 1, allowedActions: ['create', 'overview'] }
}

function portfolio(search: string) {
  return {
    activeProjects: 1,
    redProjects: search.includes('health=red') ? 1 : 0,
    pendingReviews: 2,
    severeBugs: 1,
    total: 1,
    items: [
      {
        code: 'shop',
        name: '门店收银',
        ownerId: me.id,
        ownerName: '林夏',
        departmentId: dept,
        departmentName: '门店部',
        status: 'active',
        currentVersion: 'v1.0',
        currentPhase: 'prototype',
        phaseStatus: 'in_progress',
        requirementPassed: 1,
        requirementTotal: 4,
        blockers: 0,
        pendingReviews: 2,
        severeBugs: 1,
        overdueTasks: 0,
        health: 'red',
        healthReasons: ['dependency_overdue'],
        lastActivity: '2026-11-30T01:00:00Z',
      },
    ],
  }
}

function posted(init?: RequestInit) {
  return typeof init?.body === 'string' ? init.body : ''
}

async function fill(wrapper: VueWrapper, id: string, value: string) {
  await wrapper.get(`#${id}`).setValue(value)
}

function clickText(wrapper: VueWrapper, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) throw new Error(`missing button ${text}`)
  return button.trigger('click')
}

async function submitProject(wrapper: VueWrapper) {
  wrapper
    .get('#project-name')
    .element.closest('form')
    ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

describe('projects page', () => {
  it('creates a project with the new profile fields', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments')
        return json({ items: [{ id: dept, name: '门店部' }] })
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      if (url.pathname === '/api/projects') return json(shop)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
    const card = wrapper.get('a.project-card')
    const cardName = card.get('.line-clamp-2')
    expect(cardName.text()).toBe('门店收银')
    expect(cardName.attributes('title')).toBe('门店收银')
    expect(cardName.classes()).toContain('line-clamp-2')
    expect(cardName.classes()).not.toContain('block')
    expect(card.text()).toContain('负责人 林夏')
    expect(card.text()).toContain('当前版本 v1.0')
    expect(card.text()).toContain('我的待办 3')
    expect(card.text()).toContain('我的角色 项目经理')
    const cardsBtn = wrapper.findAll('button').find((item) => item.text() === '卡片')
    const tableBtn = wrapper.findAll('button').find((item) => item.text() === '表格')
    expect(cardsBtn?.attributes('aria-pressed')).toBe('true')
    expect(tableBtn?.attributes('aria-pressed')).toBe('false')
    expect(cardsBtn?.classes()).toContain('pressable')
    await tableBtn?.trigger('click')
    await flushPromises()
    expect(
      wrapper
        .findAll('button')
        .find((item) => item.text() === '表格')
        ?.attributes('aria-pressed'),
    ).toBe('true')
    expect(
      wrapper
        .findAll('button')
        .find((item) => item.text() === '卡片')
        ?.attributes('aria-pressed'),
    ).toBe('false')
    const owner = card.get('[data-testid="project-card-owner"]')
    expect(owner.classes()).toContain('text-ink')
    expect(owner.classes()).not.toContain('text-primary')
    expect(card.classes()).toContain('project-card')
    expect(card.classes()).not.toContain('text-primary')
    await clickText(wrapper, '新建项目')
    await vi.waitFor(() => wrapper.get('#project-code'))
    await fill(wrapper, 'project-code', 'late')
    await fill(wrapper, 'project-name', '晚班')
    await fill(wrapper, 'project-department', dept)
    await fill(wrapper, 'project-start', '2026-02-01')
    await fill(wrapper, 'project-end', '2026-03-01')
    await fill(wrapper, 'project-summary', '静室结账')
    expect((wrapper.get('#project-owner').element as HTMLSelectElement).value).toBe(me.id)
    expect(wrapper.text()).toContain('负责人')
    await submitProject(wrapper)
    const created = calls.find((item) => item.method === 'POST' && item.path === '/api/projects')
    expect(JSON.parse(created?.body ?? '{}')).toEqual({
      code: 'late',
      name: '晚班',
      departmentId: dept,
      startsOn: '2026-02-01',
      endsOn: '2026-03-01',
      summary: '静室结账',
      template: 'zh-CN',
      onboarding: false,
      ownerId: me.id,
    })
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="shell-path"]').text()).toContain('/projects/late'),
    )
    wrapper.unmount()
  })

  it('sends the template and opens onboarding when the box is checked', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/templates')
        return json({ items: [{ id: 'zh-CN', name: '中文', directory: 'zh' }], total: 1 })
      if (url.pathname === '/api/projects/shop/onboarding') {
        return json({
          allowedActions: [],
          backfilledPhases: 0,
          dependencies: 0,
          importedRequirements: 0,
          instructions: '',
          lastSyncOk: false,
          onboarding: true,
          publicUrl: 'http://localhost',
          repoBound: false,
          requirements: [],
          template: 'zh-CN',
        })
      }
      if (url.pathname === '/api/projects/shop') return json(shop)
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      if (url.pathname === '/api/projects') return json(shop)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
    await clickText(wrapper, '新建项目')
    await vi.waitFor(() => wrapper.get('#project-template'))
    expect(wrapper.get('#project-template').text()).toContain('标准六阶段（中文）')
    await fill(wrapper, 'project-code', 'shop')
    await fill(wrapper, 'project-name', '门店收银')
    await wrapper.get('#project-onboarding').setValue(true)
    await submitProject(wrapper)
    const created = calls.find((item) => item.method === 'POST' && item.path === '/api/projects')
    expect(JSON.parse(created?.body ?? '{}')).toMatchObject({
      code: 'shop',
      template: 'zh-CN',
      onboarding: true,
    })
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="shell-path"]').text()).toContain(
        '/projects/shop/onboarding',
      ),
    )
    wrapper.unmount()
  })

  it('asks before pausing a project, then saves the status', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments')
        return json({ items: [{ id: dept, name: '门店部' }] })
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      return json(shop)
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
    expect(wrapper.html()).toContain('有未关闭的 1 级缺陷')
    expect(wrapper.html()).toContain('在等外部依赖（未逾期）')
    expect(wrapper.html()).toContain('外部依赖快到期')
    await clickText(wrapper, '编辑项目')
    await vi.waitFor(() => wrapper.get('#project-status'))
    const profile = wrapper.get('[data-testid="project-profile-form"]')
    expect(profile.find('button').exists()).toBe(false)
    expect(wrapper.get('[data-testid="project-submit"]').text()).toContain('保存')
    await fill(wrapper, 'project-status', 'paused')
    await submitProject(wrapper)
    const dialogs = wrapper.findAll('[role="dialog"]')
    const confirm = dialogs.at(-1)
    expect(confirm?.text()).toContain('暂停或关闭之后项目只读，要改回进行中才能再改内容。')
    expect(confirm?.text()).not.toContain('把项目改成已暂停？')
    expect(calls.some((item) => item.method === 'PATCH')).toBe(false)
    await confirm
      ?.findAll('button')
      .find((item) => item.text() === '暂停项目')
      ?.trigger('click')
    await flushPromises()
    const patched = calls.find((item) => item.method === 'PATCH')
    expect(JSON.parse(patched?.body ?? '{}').status).toBe('paused')
    wrapper.unmount()
  })

  it('puts the pause confirm above the edit drawer and keeps the draft on cancel', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments')
        return json({ items: [{ id: dept, name: '门店部' }] })
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      return json(shop)
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
    await clickText(wrapper, '编辑项目')
    await vi.waitFor(() => wrapper.get('#project-status'))
    await fill(wrapper, 'project-summary', '改过的简介')
    await fill(wrapper, 'project-status', 'paused')
    await submitProject(wrapper)
    const sheet = overlayPanel(wrapper.element, '编辑项目')
    const dialog = overlayPanel(wrapper.element, '把项目“门店收银”改成已暂停？')
    expect(Number(dialog.dataset.overlayOrder)).toBeGreaterThan(Number(sheet.dataset.overlayOrder))
    expect(Number(dialog.style.zIndex)).toBeGreaterThan(Number(sheet.style.zIndex))
    expect(calls.some((item) => item.method === 'PATCH')).toBe(false)
    const cancel = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '取消',
    )
    cancel?.click()
    await flushPromises()
    expect(
      [...wrapper.element.querySelectorAll('[data-overlay]')].some(
        (item) => item.getAttribute('aria-label') === '把项目“门店收银”改成已暂停？',
      ),
    ).toBe(false)
    expect(overlayPanel(wrapper.element, '编辑项目')).toBeTruthy()
    expect((wrapper.get('#project-summary').element as HTMLTextAreaElement).value).toBe(
      '改过的简介',
    )
    expect((wrapper.get('#project-status').element as HTMLSelectElement).value).toBe('paused')

    await submitProject(wrapper)
    const again = overlayPanel(wrapper.element, '把项目“门店收银”改成已暂停？')
    const save = [...again.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '暂停项目',
    )
    save?.click()
    await flushPromises()
    const patched = calls.find((item) => item.method === 'PATCH')
    expect(JSON.parse(patched?.body ?? '{}')).toMatchObject({
      summary: '改过的简介',
      status: 'paused',
    })
    wrapper.unmount()
  })

  it('asks before closing a project, and the confirm names the action', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments')
        return json({ items: [{ id: dept, name: '门店部' }] })
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      return json(shop)
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
    await clickText(wrapper, '编辑项目')
    await vi.waitFor(() => wrapper.get('#project-status'))
    await fill(wrapper, 'project-status', 'closed')
    await submitProject(wrapper)
    const dialog = overlayPanel(wrapper.element, '把项目“门店收银”改成已关闭？')
    expect(dialog.textContent).toContain('暂停或关闭之后项目只读，要改回进行中才能再改内容。')
    expect(dialog.textContent).not.toContain('把项目改成已关闭？')
    const action = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '关闭项目',
    )
    expect(action).toBeTruthy()
    expect(action?.classList.contains('bg-primary')).toBe(true)
    expect(projectText.en.pauseProject).toBe('Pause project')
    expect(projectText.en.closeProject).toBe('Close project')
    expect(projectText.en.confirmStatusBody).toContain('read-only')
    const cancel = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '取消',
    )
    cancel?.click()
    await flushPromises()
    expect(overlayPanel(wrapper.element, '编辑项目')).toBeTruthy()
    expect((wrapper.get('#project-status').element as HTMLSelectElement).value).toBe('closed')
    wrapper.unmount()
  })

  it('filters and sorts the overview from the metric cards and column headers', async () => {
    const searches: string[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json(list())
      if (url.pathname === '/api/portfolio') {
        searches.push(url.search)
        return json(portfolio(url.search))
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('总览'))
    await clickText(wrapper, '总览')
    await vi.waitFor(() => expect(wrapper.find('table.list-table tbody tr').exists()).toBe(true))
    const phase = wrapper.get('tbody tr').findAll('td')[4]
    expect(phase?.findAll('span').map((line) => line.text())).toEqual(['原型', '进行中'])
    expect(phase?.findAll('.whitespace-nowrap')).toHaveLength(2)
    expect(wrapper.html()).toContain('外部依赖逾期')
    expect(wrapper.text()).toContain('1/4')
    await clickText(wrapper, '红色项目')
    await vi.waitFor(() => expect(searches.some((item) => item.includes('health=red'))).toBe(true))
    await clickText(wrapper, '阻塞')
    await vi.waitFor(() =>
      expect(
        searches.some((item) => item.includes('sort=blockers') && item.includes('order=asc')),
      ).toBe(true),
    )
    wrapper.unmount()
  })

  it('puts the owner and department under the name and ignores those sorts', async () => {
    const searches: string[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json(list())
      if (url.pathname === '/api/portfolio') {
        searches.push(url.search)
        const onlyOwner = {
          ...portfolio('').items[0],
          code: 'owner-only',
          name: '只有负责人',
          ownerName: '何舟',
          departmentName: '',
        }
        const onlyDept = {
          ...portfolio('').items[0],
          code: 'dept-only',
          name: '只有部门',
          ownerName: '',
          departmentName: '零售部',
        }
        const neither = {
          ...portfolio('').items[0],
          code: 'bare',
          name: '都没有',
          ownerName: '',
          departmentName: '',
        }
        return json({
          ...portfolio(url.search),
          total: 4,
          items: [portfolio('').items[0], onlyOwner, onlyDept, neither],
        })
      }
      return json({ items: [], total: 0 })
    })
    const byOwner = await mountApp('/projects?view=overview&sort=owner')
    await vi.waitFor(() => expect(byOwner.text()).toContain('门店收银'))
    const headers = byOwner.findAll('thead th').map((cell) => cell.text())
    expect(headers.some((text) => text.includes('负责人'))).toBe(false)
    expect(headers.some((text) => text.includes('部门'))).toBe(false)
    expect(byOwner.find('[aria-label="负责人"]').exists()).toBe(true)
    expect(byOwner.find('[aria-label="部门"]').exists()).toBe(true)
    const lines = byOwner.findAll('tbody tr').map((row) => row.find('.subline'))
    expect(lines[0]?.text()).toBe('林夏 · 门店部')
    expect(lines[0]?.attributes('title')).toBe('林夏 · 门店部')
    expect(lines[1]?.text()).toBe('何舟')
    expect(lines[2]?.text()).toBe('零售部')
    expect(lines[3]?.exists()).toBe(false)
    expect(byOwner.get('th[aria-sort="ascending"]').text()).toContain('名称')
    expect(searches.some((item) => item.includes('sort=owner'))).toBe(false)
    expect(byOwner.text()).not.toContain('服务暂时不可用')
    byOwner.unmount()

    searches.length = 0
    const byDept = await mountApp('/projects?view=overview&sort=department')
    await vi.waitFor(() => expect(byDept.text()).toContain('门店收银'))
    expect(byDept.get('th[aria-sort="ascending"]').text()).toContain('名称')
    expect(searches.some((item) => item.includes('sort=department'))).toBe(false)
    expect(byDept.text()).not.toContain('服务暂时不可用')
    byDept.unmount()
  })

  it('shows the dependency health reasons in English', async () => {
    localStorage.setItem('guanka.locale', 'en')
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json(list())
      if (url.pathname === '/api/portfolio') return json(portfolio(url.search))
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects')
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('门店收银'))
      expect(wrapper.html()).toContain('Waiting on an external dependency (not overdue)')
      expect(wrapper.html()).toContain('External dependency is due within 3 days')
      await clickText(wrapper, 'Overview')
      await vi.waitFor(() => expect(wrapper.html()).toContain('External dependency is overdue'))
    } finally {
      wrapper.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('explains the project code and opens the drawer from the address', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/templates') {
        return json({ items: [{ id: 'zh-CN', name: '中文', directory: 'zh' }], total: 1 })
      }
      if (url.pathname === '/api/projects' && (init?.method ?? 'GET') === 'GET') return json(list())
      if (url.pathname === '/api/projects') {
        return json(
          {
            error: {
              code: 'VALIDATION_FAILED',
              message: 'bad code',
              details: [{ location: 'body.code', message: 'invalid' }],
            },
          },
          422,
        )
      }
      return json({ items: [], total: 0 })
    })
    const opened = await mountApp('/projects?create=1')
    await vi.waitFor(() => opened.get('#project-code'))
    const hint = opened.get('[data-testid="project-code-hint"]')
    expect(opened.get('#project-code').attributes('aria-describedby')).toBe('project-code-hint')
    expect(opened.get('#project-code').attributes('aria-invalid')).toBeUndefined()
    expect(hint.text()).toContain('小写字母开头')
    expect(hint.text()).toContain('建好后不能改')
    expect(hint.classes()).not.toContain('text-danger')
    expect(opened.get('[data-testid="project-submit"]').attributes('disabled')).toBeDefined()
    expect(opened.text()).toContain('带六个阶段的默认通过规则和过闸标准')
    await fill(opened, 'project-code', 'Bad')
    await flushPromises()
    expect(opened.get('[data-testid="project-code-hint"]').classes()).toContain('text-danger')
    expect(opened.get('#project-code').attributes('aria-invalid')).toBe('true')
    expect(opened.get('[data-testid="project-submit"]').attributes('disabled')).toBeDefined()
    await fill(opened, 'project-code', 'shop')
    await fill(opened, 'project-name', '门店')
    await flushPromises()
    expect(opened.get('[data-testid="project-code-hint"]').classes()).not.toContain('text-danger')
    expect(opened.get('#project-code').attributes('aria-invalid')).toBeUndefined()
    expect(opened.get('[data-testid="project-submit"]').attributes('disabled')).toBeUndefined()
    await submitProject(opened)
    expect(opened.get('[data-testid="project-code-hint"]').classes()).toContain('text-danger')
    expect(opened.text()).not.toContain('请检查这一项')
    opened.unmount()
  })

  it('marks a paused or closed project on its card and leaves an active one unmarked', async () => {
    const paused = {
      ...shop,
      id: '00000000-0000-0000-0000-000000000011',
      code: 'old',
      name: '旧门店',
      status: 'paused',
    }
    const closed = {
      ...shop,
      id: '00000000-0000-0000-0000-000000000012',
      code: 'gone',
      name: '关门店',
      status: 'closed',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') {
        return json({ items: [shop, paused, closed], total: 3, allowedActions: ['create'] })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects')
    await vi.waitFor(() => expect(wrapper.text()).toContain('关门店'))
    const marks = wrapper.findAll('[data-testid="project-status"]').map((item) => item.text())
    expect(marks).toEqual(['已暂停', '已关闭'])
    expect(wrapper.text()).toContain('门店收银')
    wrapper.unmount()
  })
})
