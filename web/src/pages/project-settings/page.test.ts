import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const waiting = {
  id: '00000000-0000-0000-0000-0000000000a1',
  name: 'Claude',
  kind: 'claude',
  role: 'developer',
  enabled: true,
  ownerName: 'Ada',
  memberId: '00000000-0000-0000-0000-0000000000b1',
}
const connected = {
  ...waiting,
  id: '00000000-0000-0000-0000-0000000000a2',
  name: 'Codex',
  kind: 'codex',
  lastUsedAt: '2026-11-29T01:05:00Z',
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('agent connection guide', () => {
  it('shows who is waiting, who is connected, and a config for each tool', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop' && init?.method === 'GET') return json(project)
      if (url.pathname === '/api/projects/shop/members') return json({ items: [] })
      if (url.pathname === '/api/projects/shop/phases') return json([])
      if (url.pathname === '/api/projects/shop/agents' && init?.method === 'POST') {
        return json({
          token: 'gk_secret',
          mcpJson: JSON.stringify({
            mcpServers: {
              guanka: {
                type: 'http',
                url: 'http://localhost:3000/mcp',
                headers: { Authorization: 'Bearer ${GUANKA_TOKEN}' },
              },
            },
          }),
          agent: { ...waiting, name: '助手' },
        })
      }
      if (url.pathname === '/api/projects/shop/agents') {
        return json({ items: [waiting, connected] })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => expect(wrapper.text()).toContain('等待第一次连接'))
    expect(wrapper.text()).toContain('已连接')
    expect(wrapper.text()).toContain('Claude')
    expect(wrapper.text()).toContain('Ada')

    const name = wrapper.get('#agent-name')
    await name.setValue('助手')
    await name.element
      .closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('gk_secret'))
    expect(wrapper.text()).toContain('.mcp.json')
    expect(wrapper.text()).toContain('GUANKA_TOKEN')
    expect(wrapper.text()).toContain('get_board')

    const cursor = wrapper.findAll('button').find((item) => item.text() === 'Cursor')
    expect(cursor).toBeTruthy()
    await cursor!.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('~/.cursor/mcp.json'))
    expect(wrapper.text()).toContain('Bearer gk_secret')

    const codex = wrapper.findAll('button').find((item) => item.text() === 'Codex')
    await codex!.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('bearer_token_env_var'))

    const other = wrapper.findAll('button').find((item) => item.text() === '其他')
    await other!.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Authorization: Bearer gk_secret'))
    wrapper.unmount()
  })

  it('saves the way of working', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop/phases') return json([])
      if (url.pathname === '/api/projects/shop/members') return json({ items: [], total: 0 })
      if (url.pathname === '/api/projects/shop' && init?.method === 'GET') return json(project)
      if (url.pathname.endsWith('/settings/methodology') && init?.method === 'PUT') {
        return json({
          skippedPhases: ['prototype'],
          sprintDays: 7,
          digestEnabled: false,
          digestAt: '09:00',
          reviewRemindDays: 2,
        })
      }
      if (url.pathname.endsWith('/settings/methodology')) {
        return json({
          skippedPhases: [],
          sprintDays: 14,
          digestEnabled: false,
          digestAt: '09:00',
          reviewRemindDays: 2,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=methodology')
    await vi.waitFor(() => expect(wrapper.text()).toContain('只影响之后登记的需求'))
    const box = wrapper.get('input[name="skip-prototype"]')
    await box.setValue(true)
    const save = wrapper.findAll('button').find((button) => button.text() === '保存')
    await save?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    const saved = fetchMock.mock.calls.find((call) => {
      const input = call[0]
      const url = input instanceof Request ? input.url : String(input)
      const method = input instanceof Request ? input.method : call[1]?.method
      return url.endsWith('/settings/methodology') && method === 'PUT'
    })
    expect(saved).toBeTruthy()
    const request = saved?.[0]
    const raw = request instanceof Request ? await request.clone().text() : String(saved?.[1]?.body)
    expect(raw).toContain('prototype')
    wrapper.unmount()
  })
})

const ada = {
  id: '00000000-0000-0000-0000-0000000000d1',
  kind: 'human',
  userId: '00000000-0000-0000-0000-0000000000d1',
  name: '林夏',
  role: 'developer',
  status: 'active',
  email: 'lin@example.com',
}
const paused = {
  ...ada,
  id: '00000000-0000-0000-0000-0000000000d2',
  userId: '00000000-0000-0000-0000-0000000000d2',
  name: '周宁',
  role: 'tester',
  status: 'disabled',
  email: 'zhou@example.com',
}
const agent = {
  id: '00000000-0000-0000-0000-0000000000a1',
  name: 'Claude',
  kind: 'claude',
  role: 'developer',
  enabled: true,
  ownerName: '林夏',
}

function settings(
  url: URL,
  init: RequestInit | undefined,
  mode: 'hang' | 'error' | 'empty' | 'data',
) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop' && (init?.method ?? 'GET') === 'GET') {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    return json({ ...project, onboarding: true })
  }
  if (url.pathname === '/api/projects/shop/members' && (init?.method ?? 'GET') === 'GET') {
    return json({ items: mode === 'empty' ? [] : [ada, paused], total: mode === 'empty' ? 0 : 2 })
  }
  if (url.pathname === '/api/projects/shop/phases' && (init?.method ?? 'GET') === 'GET') {
    return json([
      { phase: 'requirement', passRule: 'all', criteria: ['需求写清楚'], approvers: [] },
    ])
  }
  if (url.pathname === '/api/projects/shop/agents' && (init?.method ?? 'GET') === 'GET') {
    return json({ items: mode === 'empty' ? [] : [agent], total: mode === 'empty' ? 0 : 1 })
  }
  if (url.pathname === '/api/users') return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

function posted(init?: RequestInit) {
  return typeof init?.body === 'string' ? init.body : ''
}

describe('project settings page', () => {
  it('shows loading, an error, an empty member list, and the project name', async () => {
    stubFetch((url, init) => settings(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/settings')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => settings(url, init, 'error'))
    const failed = await mountApp('/projects/shop/settings')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url, init) => settings(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/settings?tab=members')
    await vi.waitFor(() => empty.get('#member-email'))
    expect(empty.findAll('ul li')).toHaveLength(0)
    expect(empty.text()).not.toContain('林夏')
    empty.unmount()

    stubFetch((url, init) => settings(url, init, 'data'))
    const data = await mountApp('/projects/shop/settings')
    await vi.waitFor(() =>
      expect(data.get('#project-name').element).toHaveProperty('value', '门店'),
    )
    expect(data.text()).toContain('项目设置')
    expect(data.text()).toContain('下载仓库模板')
    expect(data.text()).toContain('继续接入')
    data.unmount()
  })

  it('renames the project, adds a member, and changes role, disable, and restore', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings')
    await vi.waitFor(() => wrapper.get('#project-name'))
    await wrapper.get('#project-name').setValue('门店改名')
    await wrapper
      .get('#project-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    const members = await mountApp('/projects/shop/settings?tab=members')
    await vi.waitFor(() => members.get('#member-email'))
    await members.get('#member-email').setValue('lin@example.com')
    await members.get('#member-role').setValue('tester')
    await members
      .get('#member-email')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await members.get(`#member-role-${ada.id}`).setValue('manager')
    await flushPromises()
    const disable = members.findAll('button').find((button) => button.text() === '停用')
    await disable?.trigger('click')
    await flushPromises()
    const restore = members.findAll('button').find((button) => button.text() === '恢复')
    await restore?.trigger('click')
    await flushPromises()

    const hit = (path: string, method: string) =>
      calls.find((call) => call.method === method && call.path.endsWith(path))
    expect(hit('/api/projects/shop', 'PATCH')?.body).toContain('门店改名')
    expect(hit('/members', 'POST')?.body).toContain('lin@example.com')
    expect(hit('/members', 'POST')?.body).toContain('tester')
    const patches = calls.filter(
      (call) => call.method === 'PATCH' && call.path.includes('/members/'),
    )
    expect(patches.some((call) => call.body.includes('"role":"manager"'))).toBe(true)
    expect(
      patches.some(
        (call) => call.path.endsWith(ada.id) && call.body.includes('"status":"disabled"'),
      ),
    ).toBe(true)
    expect(
      patches.some(
        (call) => call.path.endsWith(paused.id) && call.body.includes('"status":"active"'),
      ),
    ).toBe(true)
    wrapper.unmount()
    members.unmount()
  })

  it('saves approvers, criteria, and the pass rule', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'PUT') bodies.push(posted(init))
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=phases')
    await vi.waitFor(() => wrapper.get('#rule-requirement'))
    await wrapper.get('#rule-requirement').setValue('any')
    await wrapper.get('#criteria-requirement').setValue('验收标准写清楚')
    const article = wrapper.findAll('article').find((item) => item.get('h2').text() === '需求')
    expect(article).toBeTruthy()
    const box = article!.get('input[type="checkbox"]')
    ;(box.element as HTMLInputElement).checked = true
    await box.trigger('change')
    const save = article!.findAll('button').find((button) => button.text() === '保存')
    await save?.trigger('click')
    await flushPromises()
    const sent = JSON.parse(bodies.at(-1) ?? '{}') as {
      passRule?: string
      criteria?: string[]
      approverIds?: string[]
    }
    expect(sent.passRule).toBe('any')
    expect(sent.criteria).toEqual(['验收标准写清楚'])
    expect(sent.approverIds).toEqual([ada.userId])
    wrapper.unmount()
  })

  it('shows a new token once, then revokes the agent', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      if (url.pathname === '/api/projects/shop/agents' && init?.method === 'POST') {
        return json({
          token: 'gk_secret',
          mcpJson: '{}',
          agent: { ...agent, name: '助手' },
        })
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => wrapper.get('#agent-name'))
    await wrapper.get('#agent-name').setValue('助手')
    await wrapper
      .get('#agent-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="token-value"]').text()).toBe('gk_secret'),
    )
    expect(wrapper.text()).toContain('令牌只显示这一次')
    const created = calls.find((call) => call.method === 'POST' && call.path.endsWith('/agents'))
    expect(created?.body).toContain('助手')
    expect(created?.body).not.toContain('ownerId')

    const close = wrapper.findAll('button').find((button) => button.text() === '关闭')
    await close?.trigger('click')
    await wrapper.get('[data-testid="confirm-action"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="token-value"]').exists()).toBe(false)

    const revoke = wrapper.findAll('button').find((button) => button.text() === '吊销')
    await revoke?.trigger('click')
    await wrapper.get('[data-testid="confirm-action"]').trigger('click')
    await flushPromises()
    expect(
      calls.some(
        (call) => call.method === 'POST' && call.path.endsWith(`/agents/${agent.id}/revoke`),
      ),
    ).toBe(true)
    wrapper.unmount()
  })
})

const boundRepo = {
  bound: true,
  url: 'https://example.com/shop.git',
  branch: 'main',
  docDir: 'docs',
  convention: 'zh',
  credentialSet: true,
  webhookSecretSet: true,
  webhooks: {
    github: 'http://localhost:3000/hooks/github/11111111-1111-1111-1111-111111111111',
    gitea: 'http://localhost:3000/hooks/gitea/11111111-1111-1111-1111-111111111111',
    gitlab: 'http://localhost:3000/hooks/gitlab/11111111-1111-1111-1111-111111111111',
  },
  lastSync: {
    ok: true,
    commit: 'abc123',
    changed: 6,
    issues: 2,
    syncedAt: '2026-11-30T01:00:00Z',
  },
  allowedActions: ['edit', 'sync'],
}

function repoSettings(
  url: URL,
  init: RequestInit | undefined,
  mode: 'hang' | 'error' | 'empty' | 'data' | 'sync-only',
) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop' && (init?.method ?? 'GET') === 'GET')
    return json(project)
  if (url.pathname === '/api/projects/shop/members') return json({ items: [], total: 0 })
  if (url.pathname === '/api/projects/shop/phases') return json([])
  if (url.pathname === '/api/projects/shop/agents') return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/repo/sync')) {
    return json({
      ok: true,
      commit: 'def456',
      changed: 1,
      issues: 0,
      syncedAt: '2026-11-30T02:00:00Z',
    })
  }
  if (url.pathname.endsWith('/repo')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'PUT') {
      return json({ ...boundRepo, webhookSecret: 'whsec-example' })
    }
    if (mode === 'empty') {
      return json({
        bound: false,
        credentialSet: false,
        webhookSecretSet: false,
        webhooks: { github: '', gitea: '', gitlab: '' },
        allowedActions: ['edit', 'sync'],
      })
    }
    if (mode === 'sync-only') return json({ ...boundRepo, allowedActions: ['sync'] })
    return json(boundRepo)
  }
  return json({ items: [], total: 0 })
}

describe('repository settings', () => {
  it('shows loading, an error, an empty binding, and the last sync', async () => {
    stubFetch((url, init) => repoSettings(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => repoSettings(url, init, 'error'))
    const failed = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url, init) => repoSettings(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有绑定仓库'))
    expect(empty.get('#repo-url').element).toHaveProperty('value', '')
    expect(empty.text()).not.toContain('whsec-example')
    empty.unmount()

    stubFetch((url, init) => repoSettings(url, init, 'data'))
    const data = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() =>
      expect(data.get('#repo-url').element).toHaveProperty('value', 'https://example.com/shop.git'),
    )
    expect(data.text()).toContain('已设置')
    expect(data.text()).toContain('成功')
    expect(data.text()).toContain('变更 6 个文件')
    expect(data.text()).toContain('规范问题 2')
    expect(data.text()).toContain('立即同步')
    expect(data.text()).not.toContain('whsec-example')
    data.unmount()

    stubFetch((url, init) => repoSettings(url, init, 'sync-only'))
    const reader = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(reader.text()).toContain('立即同步'))
    expect(reader.get('#repo-url').attributes('disabled')).toBeDefined()
    expect(reader.findAll('button').some((button) => button.text() === '保存')).toBe(false)
    reader.unmount()
  })

  it('saves the binding, shows the webhook secret once, and syncs', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      return repoSettings(url, init, 'empty')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => wrapper.get('#repo-url'))
    await wrapper.get('#repo-url').setValue('https://example.com/shop.git')
    await wrapper.get('#repo-branch').setValue('main')
    await wrapper.get('#repo-dir').setValue('docs')
    await wrapper.get('#repo-credential').setValue('shop-token-not-real')
    await wrapper
      .get('#repo-url')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="webhook-secret"]').text()).toBe('whsec-example'),
    )
    expect(wrapper.text()).toContain('这是仅此一次的密钥')
    const saved = calls.find((call) => call.method === 'PUT' && call.path.endsWith('/repo'))
    expect(saved?.body).toContain('https://example.com/shop.git')
    expect(saved?.body).toContain('shop-token-not-real')
    expect(saved?.body).not.toContain('whsec-example')

    const close = wrapper.findAll('button').find((button) => button.text() === '关闭')
    await close?.trigger('click')
    await wrapper.get('[data-testid="confirm-action"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="webhook-secret"]').exists()).toBe(false)

    stubFetch((url, init) => {
      calls.push({ method: init?.method ?? 'GET', path: url.pathname, body: posted(init) })
      return repoSettings(url, init, 'data')
    })
    const synced = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(synced.text()).toContain('立即同步'))
    const button = synced.findAll('button').find((item) => item.text() === '立即同步')
    await button?.trigger('click')
    await flushPromises()
    expect(calls.some((call) => call.method === 'POST' && call.path.endsWith('/repo/sync'))).toBe(
      true,
    )
    synced.unmount()
    wrapper.unmount()
  })
})
