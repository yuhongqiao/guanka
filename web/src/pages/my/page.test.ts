import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const task = {
  kind: 'task',
  id: '00000000-0000-0000-0000-000000000101',
  code: 'T1',
  title: '接好收银台',
  project: 'shop',
  projectName: '门店',
  status: 'in_progress',
  dueOn: '2000-01-01',
  overdue: true,
  ref: '',
}
const later = { ...task, id: '00000000-0000-0000-0000-000000000102', code: 'T2', title: '对账' }

function desk(items: (typeof task)[]) {
  return {
    counts: {
      tasks: items.length,
      bugs: 0,
      reviews: 1,
      cases: 0,
      blockers: 0,
      agentTasks: 0,
      claimable: 1,
    },
    groups: items.length ? [{ project: 'shop', projectName: '门店', items }] : [],
    projects: [
      {
        id: '00000000-0000-0000-0000-000000000010',
        code: 'shop',
        name: '门店',
        status: 'active',
        ownerId: me.id,
        ownerName: '林夏',
        currentVersion: 'v1.0',
        currentPhase: 'development',
        health: 'red',
        healthReasons: ['phase_overdue', 'waiting_dependency'],
        myTodoCount: 2,
        allowedActions: ['edit'],
      },
    ],
    activity: [
      {
        id: '00000000-0000-0000-0000-000000000201',
        action: 'project.status_changed',
        actorKind: 'human',
        actorName: '林夏',
        createdAt: '2026-11-30T01:00:00Z',
        label: 'paused',
        objectType: 'project',
        project: 'shop',
      },
    ],
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('workbench', () => {
  it('clears filters, shows all work and changes projects without losing navigation', async () => {
    const data = desk([])
    data.projects.push({ ...data.projects[0]!, id: '2', code: 'cafe', name: '咖啡店' })
    const seen: URLSearchParams[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: data.projects })
      if (url.pathname === '/api/my') {
        seen.push(url.searchParams)
        return json(data)
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my?project=shop&category=task&q=T1&offset=20')
    const clear = () => wrapper.findAll('button').find((button) => button.text() === '清除筛选')
    const scope = () => wrapper.get('select[aria-label="全部项目"]')
    const current = () => wrapper.get('[data-testid="project-switch"]').text()
    await vi.waitFor(() => expect(clear()).toBeDefined())
    await clear()!.trigger('click')
    await vi.waitFor(() => expect(seen).toHaveLength(2))
    expect(seen.at(-1)?.get('project')).toBe('shop')
    expect(seen.at(-1)?.get('offset')).toBe('0')
    expect(seen.at(-1)?.has('q')).toBe(false)
    expect(seen.at(-1)?.has('category')).toBe(false)
    expect(clear()).toBeUndefined()
    expect(wrapper.text()).toContain('手上没有待办')
    await scope().setValue('')
    await vi.waitFor(() => expect(seen.at(-1)?.has('project')).toBe(false))
    expect(current()).toBe('门店')
    expect(wrapper.find('.side-nav a[href="/projects/shop/bugs"]').exists()).toBe(true)
    await scope().setValue('cafe')
    await vi.waitFor(() => expect(seen.at(-1)?.get('project')).toBe('cafe'))
    expect(current()).toBe('咖啡店')
    expect(wrapper.find('.side-nav a[href="/projects/cafe/bugs"]').exists()).toBe(true)
    expect(wrapper.find('.side-nav a[href="/projects/shop/bugs"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('uses the workbench frame and keeps the empty state', async () => {
    const emptyDesk = {
      ...desk([]),
      counts: {
        tasks: 0,
        bugs: 0,
        reviews: 0,
        cases: 0,
        blockers: 0,
        agentTasks: 0,
        claimable: 0,
      },
      projects: [],
      groups: [],
      activity: [],
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') return json(emptyDesk)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('手上没有待办'))
    expect(wrapper.text()).toContain('还没有参与的项目')
    expect(wrapper.find('a[href="/projects?create=1"]').exists()).toBe(false)
    wrapper.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') return json(emptyDesk)
      if (url.pathname === '/api/projects')
        return json({ items: [], total: 0, allowedActions: ['create'] })
      return json({ items: [], total: 0 })
    })
    const create = await mountApp('/my')
    await vi.waitFor(() => expect(create.text()).toContain('新建项目'))
    expect(create.text()).toContain('手上没有待办')
    expect(create.text()).toContain('还没有参与的项目')
    expect(create.find('a[href="/projects?create=1"]').text()).toContain('新建项目')
    create.unmount()
  })

  it('groups work by project and can limit tasks to the current sprint', async () => {
    const seen: string[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        seen.push(url.search)
        const current = url.searchParams.get('sprint') === 'current'
        return json(desk(current ? [task] : [task, later]))
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('接好收银台'))
    expect(wrapper.text()).toContain('我的任务')
    expect(wrapper.text()).toContain('待我验收')
    expect(wrapper.text()).toContain('对账')
    expect(wrapper.text()).toContain('门店')
    await wrapper.get('[data-testid="work-overview"]').trigger('click')
    const headings = wrapper.findAll('h2')
    expect(headings.map((heading) => heading.text())).toEqual(
      expect.arrayContaining(['门店', '我的项目', '我的最近动态']),
    )
    for (const heading of headings) {
      expect(heading.classes()).toContain('text-base')
      expect(heading.classes()).toContain('font-semibold')
    }
    expect(wrapper.text()).toContain('进行中')
    expect(wrapper.text()).toContain('v1.0')
    expect(wrapper.text()).toContain('把项目改成 已暂停')
    expect(wrapper.html()).toContain('在等外部依赖（未逾期）')
    const link = wrapper.find('a[href="/projects/shop/tasks/00000000-0000-0000-0000-000000000101"]')
    expect(link.exists()).toBe(true)
    expect(link.classes()).not.toContain('text-danger')
    expect(wrapper.html()).toContain('text-danger')

    expect(seen[0]).toContain('kind=todos')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('我的任务'))!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.find('input[type="checkbox"]').exists()).toBe(true))
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await flushPromises()
    await vi.waitFor(() => expect(seen.some((item) => item.includes('sprint=current'))).toBe(true))
    await vi.waitFor(() => expect(wrapper.text()).not.toContain('对账'))
    expect(wrapper.text()).toContain('接好收银台')
    wrapper.unmount()
  })

  it('shows the dependency health reason in English', async () => {
    localStorage.setItem('guanka.locale', 'en')
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') return json(desk([task]))
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('接好收银台'))
      await wrapper.get('[data-testid="work-overview"]').trigger('click')
      expect(wrapper.html()).toContain('Waiting on an external dependency (not overdue)')
    } finally {
      wrapper.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('lists a task that can be claimed and claims it', async () => {
    const open = {
      kind: 'claimable',
      id: '00000000-0000-0000-0000-000000000103',
      code: 'T9',
      title: '待认领',
      project: 'shop',
      projectName: '门店',
      status: 'not_started',
      dueOn: '',
      overdue: false,
      ref: '',
    }
    const seen: string[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/claim')) return json({ id: open.id, status: 'in_progress' })
      if (url.pathname === '/api/my') {
        seen.push(url.search)
        if (url.searchParams.get('kind') === 'claimable') {
          return json({
            ...desk([]),
            groups: [{ project: 'shop', projectName: '门店', items: [open] }],
          })
        }
        return json(desk([]))
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('可认领'))
    const card = wrapper.findAll('button').find((button) => button.text().includes('可认领'))
    expect(card).toBeTruthy()
    await card!.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('待认领'))
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)
    await wrapper.get('[data-testid="claim-task"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(seen.some((item) => item.includes('kind=claimable'))).toBe(true))
    const urls = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(
      urls.some((url) => url.includes('/tasks/00000000-0000-0000-0000-000000000103/claim')),
    ).toBe(true)
    wrapper.unmount()
  })

  it('marks a claimable task blocked and lists it after one that can be done', async () => {
    const open = {
      kind: 'claimable',
      id: '00000000-0000-0000-0000-000000000103',
      code: 'T9',
      title: '待认领',
      project: 'shop',
      projectName: '门店',
      status: 'not_started',
      overdue: false,
    }
    const blocked = {
      ...open,
      id: '00000000-0000-0000-0000-000000000104',
      code: 'T10',
      title: '等接口',
      blocked: true,
      blockReason: '等对方接口',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        return json({
          ...desk([]),
          groups: [{ project: 'shop', projectName: '门店', items: [open, blocked] }],
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my?kind=claimable')
    await vi.waitFor(() => expect(wrapper.text()).toContain('等接口'))
    const row = wrapper.findAll('li').find((item) => item.text().includes('T10'))
    expect(row?.text()).toContain('阻塞')
    expect(row?.get('[data-status="blocked"]').attributes('title')).toBe('等对方接口')
    const text = wrapper.text()
    expect(text.indexOf('T9')).toBeLessThan(text.indexOf('T10'))
    wrapper.unmount()
  })

  it('renders reviews from the combined queue in one line', async () => {
    const review = {
      kind: 'review',
      id: '00000000-0000-0000-0000-000000000301',
      code: 'REQ-001',
      title: 'requirement',
      project: 'shop',
      projectName: '门店',
      status: 'pending',
      dueOn: '',
      overdue: false,
      phase: 'requirement',
      version: 'v1.0',
      count: 2,
      applicant: '林夏',
      at: '2026-12-01T08:00:00Z',
    }
    const counts = {
      tasks: 0,
      bugs: 0,
      reviews: 1,
      cases: 0,
      blockers: 0,
      agentTasks: 0,
      claimable: 0,
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        if (url.searchParams.get('kind') === 'todos') {
          return json({
            counts,
            groups: [{ project: 'shop', projectName: '门店', items: [review] }],
            projects: [],
            activity: [],
          })
        }
        return json({ counts, groups: [], projects: [], activity: [] })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() =>
      expect(wrapper.text()).toContain('需求关验收 · v1.0 · 2 条需求 · 林夏 · 2026-12-01'),
    )
    expect(wrapper.text()).not.toContain('requirement')
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        if (url.searchParams.get('kind') === 'todos') {
          return json({
            counts,
            groups: [{ project: 'shop', projectName: '门店', items: [review] }],
            projects: [],
            activity: [],
          })
        }
        return json({ counts, groups: [], projects: [], activity: [] })
      }
      return json({ items: [], total: 0 })
    })
    const english = await mountApp('/my')
    try {
      await vi.waitFor(() =>
        expect(english.text()).toContain(
          'Requirements review · v1.0 · 2 requirements · 林夏 · 2026-12-01',
        ),
      )
    } finally {
      english.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('loads only the current ticket, guards stale actions and keeps past rounds read-only', async () => {
    const issue = {
      ...later,
      kind: 'bug',
      status: 'verify',
      code: 'BUG-7',
      title: '复核抹零',
      environment: 'QA',
      rowVersion: 3,
    }
    let fetches = 0
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        const past = url.searchParams.get('kind') === 'done'
        const items = past
          ? [{ ...issue, status: 'closed', outcome: 'bug.reactivated', count: 2 }]
          : [issue, task]
        return json({
          ...desk([]),
          total: items.length,
          groups: [{ project: 'shop', projectName: '门店', items }],
        })
      }
      if (url.pathname.endsWith('/bugs/BUG-7')) {
        fetches++
        return json({ ...issue, rowVersion: 4, allowedActions: ['close'] })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('待验证'))
    expect(wrapper.text()).toContain('接好收银台')
    await vi.waitFor(() => expect(wrapper.text()).toContain('原单已更新'))
    expect(fetches).toBe(1)
    expect(
      vi
        .mocked(fetch)
        .mock.calls.some(([input]) =>
          String(input instanceof Request ? input.url : input).includes('/tasks/'),
        ),
    ).toBe(false)
    expect(wrapper.find('[data-testid="work-panel"]').text()).not.toContain('关闭')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('我的已办'))!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('处理 2 次'))
    expect(wrapper.text()).toContain('已重新激活')
    expect(wrapper.findAll('[data-work-code="BUG-7"]')).toHaveLength(1)
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="work-panel"]').text()).toContain('重现步骤'),
    )
    expect(wrapper.get('[data-testid="work-panel"]').find('button').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the active ticket on refresh, isolates drafts and selects the next remaining ticket only after success', async () => {
    const last = { ...task, id: 'last', code: 'T3', title: '退款' }
    let items = [task, later, last]
    let fail = true
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') return json(desk(items))
      if (url.pathname.endsWith('/complete')) {
        if (fail) return json({ error: { code: 'CONFLICT' } }, 409)
        // Another assignment arrived before the active row while we were saving.
        items = [{ ...task, id: 'new', code: 'T4' }, task, last]
        return new Response(null, { status: 204 })
      }
      const row = items.find((i) => url.pathname.endsWith('/tasks/' + i.id))
      if (row) return json({ ...row, allowedActions: ['complete'], doneWhen: '核对' + row.code })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    const panel = () => wrapper.get('[data-testid="work-panel"]')
    const choose = (code: string) =>
      wrapper.get('[data-work-code="' + code + '"] button').trigger('click')
    await vi.waitFor(() => expect(panel().text()).toContain('核对T1'))
    await choose('T2')
    await vi.waitFor(() => expect(panel().text()).toContain('核对T2'))
    await panel().get('textarea').setValue('第二笔已核对')
    await choose('T1')
    await vi.waitFor(() => expect(panel().text()).toContain('核对T1'))
    expect(panel().get('textarea').element.value).toBe('')
    await wrapper.get('[aria-label="下一条"]').trigger('click')
    await vi.waitFor(() => expect(panel().get('textarea').element.value).toBe('第二笔已核对'))
    await panel().get('form').trigger('submit')
    await vi.waitFor(() => expect(panel().find('[role="alert"]').exists()).toBe(true))
    expect(panel().text()).toContain('核对T2')
    fail = false
    await panel().get('form').trigger('submit')
    await vi.waitFor(() => expect(panel().text()).toContain('核对T3'))
    expect(panel().get('textarea').element.value).toBe('')
    expect(wrapper.findAll('[data-work-code]')).toHaveLength(3)
    expect(wrapper.get('[aria-label="下一条"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('hides cached actions on a failed queue refresh and restores the draft on retry', async () => {
    let offline = false
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') return offline ? json({}, 503) : json(desk([task]))
      if (url.pathname.endsWith('/tasks/' + task.id))
        return json({ ...task, allowedActions: ['complete'] })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.find('#work-detail textarea').exists()).toBe(true))
    await wrapper.get('textarea').setValue('核对中')
    offline = true
    const refresh = () =>
      wrapper
        .findAll('button')
        .find((b) => b.text() === '刷新')!
        .trigger('click')
    await refresh()
    await vi.waitFor(() => expect(wrapper.find('[role="alert"]').exists()).toBe(true))
    expect(wrapper.find('#work-detail').exists()).toBe(false)
    offline = false
    await refresh()
    await vi.waitFor(() => expect(wrapper.get('textarea').element.value).toBe('核对中'))
    wrapper.unmount()
  })

  it('opens a pending case on that case', async () => {
    const row = {
      kind: 'case',
      id: '00000000-0000-0000-0000-000000000301',
      code: 'C-2',
      title: '能退货',
      project: 'shop',
      projectName: '门店',
      status: 'pending',
      ref: 'TR-1',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/my') {
        return json({
          counts: {
            tasks: 0,
            bugs: 0,
            reviews: 0,
            cases: 1,
            blockers: 0,
            agentTasks: 0,
            claimable: 0,
          },
          groups: [{ project: 'shop', projectName: '门店', items: [row] }],
          projects: [],
          activity: [],
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my?kind=cases')
    await vi.waitFor(() => expect(wrapper.text()).toContain('能退货'))
    expect(wrapper.get('a[href="/projects/shop/test-runs/TR-1?case=C-2"]').attributes('href')).toBe(
      '/projects/shop/test-runs/TR-1?case=C-2',
    )
    wrapper.unmount()
  })
})
