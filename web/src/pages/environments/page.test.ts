import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { confirmButton, json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const person = {
  id: '00000000-0000-0000-0000-0000000000a1',
  kind: 'human',
  status: 'active',
  userId: '00000000-0000-0000-0000-0000000000a1',
  name: '林夏',
  role: 'manager',
}
const version = {
  id: '00000000-0000-0000-0000-000000000020',
  code: 'v1.0',
  scope: '第一版',
  status: 'open',
  phases: [],
}
const requirements = [
  {
    id: '00000000-0000-0000-0000-0000000000r1',
    code: 'REQ-001',
    name: '银行卡收款',
    version: 'v1.0',
    phases: [{ phase: 'development', status: 'passed', rowVersion: 1, allowedActions: [] }],
  },
  {
    id: '00000000-0000-0000-0000-0000000000r2',
    code: 'REQ-002',
    name: '还没开发完',
    version: 'v1.0',
    phases: [{ phase: 'development', status: 'in_progress', rowVersion: 1, allowedActions: [] }],
  },
]
const environment = {
  id: '00000000-0000-0000-0000-0000000000e1',
  name: '测试环境',
  purpose: 'test',
  url: 'https://test.example.com',
  note: '账号在机密信息里',
  deployedVersion: 'v1.0',
  deployedCommit: 'abc1234',
  ownerName: '林夏',
  lastDeployedAt: '2026-11-26T08:00:00Z',
  lastResult: 'success',
  rowVersion: 1,
  allowedActions: ['edit', 'credential', 'deploy'],
  credentials: [
    {
      id: '00000000-0000-0000-0000-0000000000c1',
      name: '测试账号',
      kind: 'password',
      purpose: 'test',
      allowAi: true,
      storage: 'text',
      updatedAt: '2026-11-26T00:00:00Z',
      grants: [],
      allowedActions: ['edit', 'grant', 'reveal'],
      rowVersion: 1,
    },
  ],
}
const deployment = {
  id: '00000000-0000-0000-0000-0000000000d1',
  environmentId: environment.id,
  environment: '测试环境',
  purpose: 'test',
  version: 'v1.0',
  commit: 'abc12340123456789abcdef0123456789abcdef1',
  result: 'success',
  deployedAt: '2026-11-26T08:00:00Z',
  actorKind: 'human',
  actorName: '林夏',
  bugs: ['BUG-1'],
  requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (mode === 'hang' && url.pathname.endsWith('/environments'))
    return new Promise<Response>(() => {})
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/versions')) return json({ items: [version], total: 1 })
  if (url.pathname.endsWith('/requirements')) {
    return json({ items: requirements, total: requirements.length })
  }
  if (url.pathname.endsWith('/members')) return json({ items: [person], total: 1 })
  if (url.pathname.endsWith('/deployments')) {
    if (init?.method === 'POST') return json(deployment)
    return json({ items: mode === 'data' ? [deployment] : [], total: mode === 'data' ? 1 : 0 })
  }
  if (url.pathname.endsWith('/environments')) {
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'POST') return json(environment)
    return json({ items: mode === 'data' ? [environment] : [], total: mode === 'data' ? 1 : 0 })
  }
  if (url.pathname.endsWith('/reveal')) {
    return json({
      name: '测试账号',
      kind: 'password',
      storage: 'text',
      secret: 'north-test-password',
    })
  }
  if (url.pathname.endsWith('/grants')) return json(environment.credentials[0])
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('environments page', () => {
  it('shows loading, an error, an empty list, and creates an environment', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' && typeof init.body === 'string') bodies.push(init.body)
      return page(url, init, 'empty')
    })
    const empty = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有环境'))
    expect(empty.text()).not.toContain('north-test-password')
    await empty.get('[data-testid="env-create"]').trigger('click')
    await empty.get('[data-testid="env-name"]').setValue('测试环境')
    await empty.get('[data-testid="env-url-input"]').setValue('https://test.example.com')
    await empty.get('[data-testid="env-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('测试环境'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('测试环境')) ?? '{}') as Record<
      string,
      unknown
    >
    expect(sent.purpose).toBe('test')
    expect(sent.url).toBe('https://test.example.com')
    expect(sent).not.toHaveProperty('secret')
    empty.unmount()
  })

  it('masks a secret until confirm, then records the passed requirements', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if ((init?.method === 'POST' || init?.method === 'PUT') && typeof init.body === 'string') {
        bodies.push(init.body)
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(wrapper.text()).toContain('测试环境'))
    expect(wrapper.text()).toContain('已设置')
    expect(wrapper.text()).toContain('允许 AI 读取')
    const commit = wrapper.get('[data-testid="release-commit"]')
    expect(commit.text()).toBe('abc1234')
    expect(commit.attributes('title')).toBe(deployment.commit)
    expect(commit.classes()).toContain('commit-ref')
    expect(wrapper.text()).not.toContain(deployment.commit)
    expect(wrapper.text()).toContain('REQ-001')
    expect(wrapper.get('[data-testid="env-url"]').attributes('href')).toBe(
      'https://test.example.com',
    )
    const note = wrapper.get('[data-testid="env-note"]')
    expect(note.element.textContent).toBe('账号在机密信息里')
    expect(note.classes()).toContain('whitespace-pre-wrap')
    expect(wrapper.text()).not.toContain('north-test-password')

    const search = wrapper.get('[data-testid="release-search"]')
    const releaseRow = wrapper.get('[data-testid="env-releases"]').findAll('tbody tr')[0]
    expect(releaseRow?.findAll('td')[0]?.classes()).toContain('fit')
    const environmentCell = releaseRow?.findAll('td')[1]
    expect(environmentCell?.classes()).toContain('cap')
    expect(environmentCell?.classes()).not.toContain('primary')
    expect(environmentCell?.get('.cell-clip').attributes('title')).toBe('测试环境')
    expect(releaseRow?.findAll('td')[5]?.classes()).toContain('fit')
    const requirementsCell = releaseRow?.findAll('td')[6]
    expect(requirementsCell?.classes()).toContain('primary')
    expect(requirementsCell?.get('a.code-token').attributes('href')).toBe(
      '/projects/shop/requirements/REQ-001',
    )
    const primaryHead = wrapper.get('[data-testid="env-releases"]').get('th[data-primary]')
    expect(primaryHead.classes()).toContain('primary')
    expect(primaryHead.text()).toContain('包含的需求与缺陷')
    expect(requirementsCell?.get('a[href="/projects/shop/bugs/BUG-1"]').text()).toBe('BUG-1')
    expect(search.attributes('placeholder')).toBe('搜索环境、版本、提交号或说明')
    expect(search.attributes('aria-label')).toBe('搜索环境、版本、提交号或说明')
    await search.setValue('abc')
    await search.trigger('keydown.enter')
    await flushPromises()
    const header = (label: string) =>
      wrapper.findAll('th button').find((button) => button.text() === label)
    await header('环境')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="ascending"]').text()).toContain('环境')
    await header('环境')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('环境')
    const urls = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(urls.some((url) => url.includes('/deployments') && url.includes('limit=20'))).toBe(true)
    expect(urls.some((url) => url.includes('search=abc'))).toBe(true)
    expect(urls.some((url) => url.includes('sort=environment') && url.includes('order=asc'))).toBe(
      true,
    )
    expect(urls.some((url) => url.includes('sort=environment') && url.includes('order=desc'))).toBe(
      true,
    )

    await wrapper.get('[data-testid="env-reveal"]').trigger('click')
    await vi.waitFor(() => expect(document.body.textContent).toContain('会留下查看记录。'))
    expect(wrapper.text()).not.toContain('north-test-password')
    await confirmButton('confirm-cancel').trigger('click')
    await wrapper.get('[data-testid="env-reveal"]').trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="env-secret"]').text()).toContain('north-test-password'),
    )
    await wrapper.get('[data-testid="env-reveal-close"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('north-test-password')

    await wrapper.get('[data-testid="env-deploy"]').trigger('click')
    await vi.waitFor(() => wrapper.get('[data-testid="deploy-req-REQ-001"]'))
    const passed = wrapper.get('[data-testid="deploy-req-REQ-001"]').element as HTMLInputElement
    const open = wrapper.get('[data-testid="deploy-req-REQ-002"]').element as HTMLInputElement
    expect(passed.checked).toBe(true)
    expect(open.checked).toBe(false)
    await wrapper.get('[data-testid="deploy-commit"]').setValue('def5678')
    await wrapper.get('[data-testid="deploy-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('def5678'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('def5678')) ?? '{}') as {
      requirements: string[]
      result: string
      environmentId: string
      deployedAt?: string
    }
    expect(sent.requirements).toEqual(['REQ-001'])
    expect(sent.result).toBe('success')
    expect(sent.environmentId).toBe(environment.id)
    expect(sent.deployedAt).toBeUndefined()

    await wrapper.get('[data-testid="env-deploy"]').trigger('click')
    await vi.waitFor(() => wrapper.get('[data-testid="deploy-at"]'))
    await wrapper.get('[data-testid="deploy-commit"]').setValue('ghi9012')
    await wrapper.get('[data-testid="deploy-at"]').setValue('2026-11-27T09:30')
    await wrapper.get('[data-testid="deploy-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('ghi9012'))).toBe(true))
    const timed = JSON.parse(bodies.find((body) => body.includes('ghi9012')) ?? '{}') as {
      deployedAt?: string
    }
    expect(timed.deployedAt).toBe('2026-11-27T09:30')

    await wrapper.get('[data-testid="env-grant"]').trigger('click')
    await wrapper.get(`[data-testid="grant-${person.userId}"]`).setValue(true)
    await wrapper.get('[data-testid="grant-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes(person.userId))).toBe(true))
    const grant = JSON.parse(bodies.find((body) => body.includes(person.userId)) ?? '{}') as {
      userIds: string[]
    }
    expect(grant.userIds).toEqual([person.userId])

    await wrapper.get('[data-testid="env-credential"]').trigger('click')
    await wrapper.get('[data-testid="cred-ai"]').setValue(true)
    await wrapper.get('[data-testid="cred-purpose"]').setValue('production')
    expect((wrapper.get('[data-testid="cred-ai"]').element as HTMLInputElement).disabled).toBe(true)
    await wrapper.get('[data-testid="cred-name"]').setValue('门店账号')
    await wrapper.get('[data-testid="cred-secret"]').setValue('shop-test-password')
    await wrapper.get('[data-testid="cred-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('门店账号'))).toBe(true))
    const secret = JSON.parse(bodies.find((body) => body.includes('门店账号')) ?? '{}') as {
      secret?: string
      allowAi?: boolean
      purpose?: string
    }
    expect(secret.purpose).toBe('production')
    expect(secret.secret).toBe('shop-test-password')
    expect(secret.allowAi).toBe(false)
    await vi.waitFor(() => expect(wrapper.text()).not.toContain('shop-test-password'))
    wrapper.unmount()
  })

  it('preselects testing-passed requirements for production and development-passed for test', async () => {
    const production = {
      ...environment,
      id: '00000000-0000-0000-0000-0000000000e2',
      name: '生产环境',
      purpose: 'production',
    }
    const rows = [
      {
        ...requirements[0],
        phases: [
          { phase: 'development', status: 'passed', rowVersion: 1, allowedActions: [] },
          { phase: 'testing', status: 'passed', rowVersion: 1, allowedActions: [] },
        ],
      },
      {
        ...requirements[1],
        name: '测试被挡住',
        phases: [
          { phase: 'development', status: 'passed', rowVersion: 1, allowedActions: [] },
          { phase: 'testing', status: 'blocked', rowVersion: 1, allowedActions: [] },
        ],
      },
    ]
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/requirements')) return json({ items: rows, total: rows.length })
      if (url.pathname.endsWith('/environments')) {
        return json({ items: [environment, production], total: 2 })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(wrapper.text()).toContain('生产环境'))
    await wrapper.get('[data-testid="env-deploy"]').trigger('click')
    await vi.waitFor(() => wrapper.get('[data-testid="deploy-req-REQ-001"]'))
    expect(wrapper.get('[data-testid="deploy-version"]').text()).toContain('不指定')
    const checked = (code: string) =>
      (wrapper.get(`[data-testid="deploy-req-${code}"]`).element as HTMLInputElement).checked
    expect(checked('REQ-001')).toBe(true)
    expect(checked('REQ-002')).toBe(true)
    await wrapper.get('[data-testid="deploy-env"]').setValue(production.id)
    await flushPromises()
    expect(checked('REQ-001')).toBe(true)
    expect(checked('REQ-002')).toBe(false)
    wrapper.unmount()
  })

  it('hides the sign-in note when it is empty and keeps line breaks when it is set', async () => {
    const wrapped = { ...environment, note: '账号 admin\n密码在机密信息里' }
    const blank = {
      ...environment,
      id: '00000000-0000-0000-0000-0000000000e2',
      name: '验收环境',
      note: '',
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/environments')) {
        return json({ items: [wrapped, blank], total: 2 })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(wrapper.text()).toContain('验收环境'))
    const notes = wrapper.findAll('[data-testid="env-note"]')
    expect(notes).toHaveLength(1)
    expect(notes[0]?.element.textContent).toBe('账号 admin\n密码在机密信息里')
    expect(notes[0]?.classes()).toContain('whitespace-pre-wrap')
    const cards = wrapper.findAll('[data-testid="env-card"]')
    expect(cards[1]?.text()).toContain('验收环境')
    expect(cards[1]?.find('[data-testid="env-note"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('says a release filter matched nothing, and an empty list stays as it was', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/deployments') && url.searchParams.get('search') === 'missing') {
        return json({ items: [], total: 0 })
      }
      return page(url, init, 'data')
    })
    const filtered = await mountApp('/projects/shop/environments?q=missing')
    await vi.waitFor(() => expect(filtered.text()).toContain('没有符合条件的发布记录。'))
    expect(filtered.text()).not.toContain('还没有发布记录')
    filtered.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有发布记录'))
    expect(empty.text()).not.toContain('没有符合条件的发布记录。')
    empty.unmount()
  })

  it.each([
    { bugs: [], expected: '—' },
    { bugs: ['BUG-1'], expected: 'BUG-1' },
  ])('shows $expected when a release includes no requirements', async ({ bugs, expected }) => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/deployments') && init?.method !== 'POST') {
        return json({ items: [{ ...deployment, requirements: [], bugs }], total: 1 })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/environments')
    await vi.waitFor(() => expect(wrapper.text()).toContain('测试环境'))
    const cell = wrapper.get('[data-testid="env-releases"]').findAll('tbody td.primary')[0]
    expect(cell?.text()).toBe(expected)
    expect(cell?.find('.code-token').exists()).toBe(false)
    wrapper.unmount()
  })
})
