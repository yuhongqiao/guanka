import { QueryClient } from '@tanstack/vue-query'
import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { queryClient } from '@/api/query'
import { i18n } from '@/i18n'
import { confirmButton, json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'
import settingsText from './i18n'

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

function agentShell(members: unknown) {
  stubFetch((url, init) => {
    if (url.pathname === '/api/auth/me') return json(me)
    if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
    if (url.pathname === '/api/projects/shop' && init?.method === 'GET') return json(project)
    if (url.pathname === '/api/projects/shop/members') return json(members)
    if (url.pathname === '/api/projects/shop/phases') return json([])
    if (url.pathname === '/api/projects/shop/agents') return json({ items: [], total: 0 })
    return json({ items: [], total: 0 })
  })
}

describe('agent connection guide', () => {
  it('defaults the owner to me when members are already cached', async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    })
    client.setQueryData(['me'], me)
    client.setQueryData(['projects', 'shop', 'members'], {
      items: [
        {
          id: 'm1',
          kind: 'human',
          userId: me.id,
          name: 'Ada',
          role: 'manager',
          status: 'active',
        },
      ],
      total: 1,
    })
    agentShell({ items: [], total: 0 })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents', client)
    await vi.waitFor(() => wrapper.get('#agent-owner'))
    expect((wrapper.get('#agent-owner').element as HTMLSelectElement).value).toBe(me.id)
    const add = wrapper.findAll('button').find((button) => button.text() === '添加代理')
    expect(add?.attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('does not preselect an owner when me is not an option', async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    })
    client.setQueryData(['me'], me)
    client.setQueryData(['projects', 'shop', 'members'], {
      items: [
        {
          id: 'm-biz',
          kind: 'human',
          userId: '00000000-0000-0000-0000-000000000099',
          name: '业务员',
          role: 'business',
          status: 'active',
        },
      ],
      total: 1,
    })
    agentShell({ items: [], total: 0 })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents', client)
    await vi.waitFor(() => wrapper.get('#agent-owner'))
    expect((wrapper.get('#agent-owner').element as HTMLSelectElement).value).toBe('')
    const add = wrapper.findAll('button').find((button) => button.text() === '添加代理')
    expect(add?.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('shows who is waiting, who is connected, and a config for each tool', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop' && init?.method === 'GET') return json(project)
      if (url.pathname === '/api/projects/shop/members') {
        return json({
          items: [
            {
              id: me.id,
              kind: 'human',
              userId: me.id,
              name: 'Ada',
              role: 'developer',
              status: 'active',
            },
            {
              id: '00000000-0000-0000-0000-0000000000b1',
              kind: 'human',
              userId: '00000000-0000-0000-0000-0000000000b1',
              name: '业务员',
              role: 'business',
              status: 'active',
            },
          ],
        })
      }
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
    expect((wrapper.get('#agent-owner').element as HTMLSelectElement).value).toBe(me.id)
    expect(wrapper.get('#agent-owner').text()).not.toContain('业务员')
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

  it('lists what an AI can and cannot do under the form', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop' && init?.method === 'GET') return json(project)
      if (url.pathname === '/api/projects/shop/members') return json({ items: [] })
      if (url.pathname === '/api/projects/shop/phases') return json([])
      if (url.pathname === '/api/projects/shop/agents') return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => wrapper.get('#agent-name'))
    const note = 'AI 实际能做的，是它的角色和上面这些的交集。例如角色是访客的 AI 只能查看。'
    const html = wrapper.html()
    expect(html.indexOf(note)).toBeGreaterThan(html.indexOf('id="agent-name"'))
    const section = wrapper.findAll('section').find((item) => item.text().includes(note))
    expect(section?.findAll('li').map((item) => item.text())).toEqual([
      '查看项目成员、需求、迭代和交付记录，管理文档与附件',
      '整理待排期需求、批量安排版本、拆分和导入任务',
      '指派和认领任务、记工时、排计划、交完成依据和主文档',
      '维护用例、执行并完成测试单、筛选待回归项、查覆盖率',
      '提报和编辑缺陷、批量转派或解决、重新激活，处理阻塞和外部依赖',
      '记发布',
      '评论',
      '申请验收、查看评审和导出验收单',
      '新增和改名缺陷模块；经授权后可管理版本、迭代、基线等',
      '验收',
      '标不做、强制放行',
      '未经单独授权删除数据或停用账号',
      '把外部依赖改成“已完成”或“不做”',
      '补录已通过的阶段',
      '读生产用途的机密信息，以及没允许 AI 读取的测试机密',
      '把新需求直接加进已过需求关的版本（会保留在“待排期”中）',
      '更改默认跳过的阶段或自行提权',
      '把已有需求移进或移出已过需求关的版本',
      '未经授权管理成员，或管理令牌、仓库和验收人',
    ])
    expect(settingsText.en.savedClose).toBe("I've saved it, close")
    expect(settingsText.en.agentScopeNote).toContain('guest can only view')
    expect(settingsText.en.cannotReadSecret).toContain('not allowed for an AI')
    expect(settingsText.en.cannotGovern).toContain('Change skipped phases')
    expect(settingsText.en.canClose).toContain('baselines with grants')
    expect(settingsText.en.cannotMovePassed).toContain('into or out of')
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
    const form = data.get('[data-testid="project-profile-form"]')
    const save = form.get('button')
    expect(save.classes()).not.toContain('w-full')
    expect(save.element.parentElement?.className).toContain('justify-end')
    expect(data.text()).toContain('项目设置')
    expect(data.text()).toContain('下载仓库模板')
    expect(data.get('[data-testid="template-download"]').classes()).not.toContain('bg-primary')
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
    await wrapper.get('#project-summary').setValue('晚班结账')
    await wrapper.get('#project-start').setValue('2026-02-01')
    await wrapper.get('#project-end').setValue('2026-03-01')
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
    const saved = JSON.parse(hit('/api/projects/shop', 'PATCH')?.body ?? '{}') as {
      name?: string
      summary?: string
      startsOn?: string
      endsOn?: string
      status?: string
    }
    expect(saved).toMatchObject({
      name: '门店改名',
      summary: '晚班结账',
      startsOn: '2026-02-01',
      endsOn: '2026-03-01',
      status: 'active',
    })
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
    expect(wrapper.get('#rule-requirement').text()).toContain('全部验收人通过')
    expect(wrapper.get('#rule-requirement').text()).toContain('任一验收人通过')
    expect(settingsText.en.passAll).toBe('All approvers must pass')
    expect(settingsText.en.passAny).toBe('Any approver can pass')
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
    expect(wrapper.get('#agent-owner').text()).toContain('林夏')
    expect(wrapper.get('#agent-owner').text()).not.toContain('周宁')
    expect(wrapper.get('#agent-role').text()).toContain('访客')
    await wrapper.get('#agent-owner').setValue(ada.userId)
    await wrapper
      .get('#agent-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="token-value"]').text()).toBe('gk_secret'),
    )
    expect(wrapper.text()).toContain('令牌只显示这一次')
    const copies = wrapper
      .findAll('button')
      .filter((button) => ['复制', '复制配置', '复制第一句话'].includes(button.text()))
    expect(copies).toHaveLength(3)
    for (const button of copies) expect(button.classes()).not.toContain('bg-primary')
    const created = calls.find((call) => call.method === 'POST' && call.path.endsWith('/agents'))
    expect(created?.body).toContain('助手')
    expect(created?.body).toContain(ada.userId)

    const saved = wrapper.findAll('button').find((button) => button.text() === '我已保存，关闭')
    expect(saved?.classes()).toContain('bg-primary')
    expect(saved?.classes()).not.toContain('bg-danger')
    await saved?.trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="confirm-action"]')).toBeNull()
    expect(wrapper.find('[data-testid="token-value"]').exists()).toBe(false)

    const revoke = wrapper.findAll('button').find((button) => button.text() === '吊销')
    await revoke?.trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    expect(
      calls.some(
        (call) => call.method === 'POST' && call.path.endsWith(`/agents/${agent.id}/revoke`),
      ),
    ).toBe(true)
    wrapper.unmount()
  })

  it('asks before dismissing a token from the corner, Escape, or the mask', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop/agents' && init?.method === 'POST') {
        return json({ token: 'gk_secret', mcpJson: '{}', agent: { ...agent, name: '助手' } })
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => wrapper.get('#agent-name'))
    await wrapper.get('#agent-name').setValue('助手')
    await wrapper.get('#agent-owner').setValue(ada.userId)
    await wrapper
      .get('#agent-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="token-value"]').text()).toBe('gk_secret'),
    )
    await expectGuardedClose(wrapper, '令牌只显示这一次', '关掉后就再也看不到这个令牌。')
    expect(wrapper.get('[data-testid="token-value"]').text()).toBe('gk_secret')
    wrapper.unmount()
  })
})

async function expectGuardedClose(
  wrapper: Awaited<ReturnType<typeof mountApp>>,
  label: string,
  body: string,
) {
  const ask = async (fire: (panel: HTMLElement) => void) => {
    const panel = overlayPanel(wrapper.element, label)
    fire(panel)
    await flushPromises()
    await vi.waitFor(() => expect(document.body.textContent).toContain(body))
    await confirmButton('confirm-cancel').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="confirm-action"]')).toBeNull()
    expect(overlayPanel(wrapper.element, label)).toBeTruthy()
  }
  await ask((panel) => {
    const corner = panel.querySelector('button[aria-label="关闭"]')
    if (!(corner instanceof HTMLButtonElement)) throw new Error('missing corner close')
    corner.click()
  })
  await ask(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  })
  await ask((panel) => {
    const order = panel.dataset.overlayOrder
    const mask = [...wrapper.element.querySelectorAll('.overlay-mask')].find(
      (item) => item instanceof HTMLElement && item.dataset.overlayOrder === order,
    )
    if (!mask) throw new Error('missing mask')
    mask.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
    )
  })
}

function lastSyncLine(page: Awaited<ReturnType<typeof mountApp>>) {
  const heading = page
    .findAll('h2')
    .find((item) => item.text() === '最近一次同步' || item.text() === 'Last sync')
  return heading?.element.nextElementSibling?.textContent ?? ''
}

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

  it('names why the last sync failed', async () => {
    const reasons = [
      ['auth', '认证失败：检查凭据，或者确认它对这个仓库有读权限'],
      ['not_found', '找不到仓库或分支：检查地址和分支名'],
      ['network', '连不上仓库：检查地址、网络或证书'],
      ['other', '详细原因在服务器日志里'],
    ] as const
    for (const [reason, sentence] of reasons) {
      stubFetch((url, init) => {
        if (url.pathname.endsWith('/repo') && (init?.method ?? 'GET') === 'GET') {
          return json({
            ...boundRepo,
            lastSync: {
              ok: false,
              changed: 0,
              issues: 1,
              syncedAt: '2026-11-30T01:00:00Z',
              reason,
            },
          })
        }
        return repoSettings(url, init, 'data')
      })
      const page = await mountApp('/projects/shop/settings?tab=repo')
      await vi.waitFor(() => expect(page.text()).toContain(sentence))
      const line = lastSyncLine(page)
      expect(line).toContain(sentence)
      expect(line).not.toContain('变更')
      expect(line).not.toContain('规范问题')
      expect(line).not.toContain(reason)
      page.unmount()
    }

    stubFetch((url, init) => {
      if (url.pathname.endsWith('/repo') && (init?.method ?? 'GET') === 'GET') {
        return json({
          ...boundRepo,
          lastSync: { ok: false, changed: 0, issues: 0, syncedAt: '2026-11-30T01:00:00Z' },
        })
      }
      return repoSettings(url, init, 'data')
    })
    const old = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => expect(lastSyncLine(old)).toContain('· 失败'))
    expect(lastSyncLine(old)).not.toContain('· 失败 ·')
    expect(lastSyncLine(old)).not.toContain('变更')
    expect(lastSyncLine(old)).not.toContain('规范问题')
    expect(old.text()).not.toContain('详细原因在服务器日志里')
    old.unmount()

    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/repo') && (init?.method ?? 'GET') === 'GET') {
        return json({
          ...boundRepo,
          lastSync: {
            ok: false,
            changed: 0,
            issues: 0,
            syncedAt: '2026-11-30T01:00:00Z',
            reason: 'auth',
          },
        })
      }
      return repoSettings(url, init, 'data')
    })
    const english = await mountApp('/projects/shop/settings?tab=repo')
    try {
      await vi.waitFor(() =>
        expect(lastSyncLine(english)).toContain(
          'Authentication failed. Check the credential, or confirm it can read this repository.',
        ),
      )
      expect(lastSyncLine(english)).not.toContain('files changed')
      expect(lastSyncLine(english)).not.toContain('spec issues')
    } finally {
      english.unmount()
      localStorage.removeItem('guanka.locale')
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('writes the new reason as soon as a manual sync fails', async () => {
    queryClient.clear()
    let failed = false
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/repo/sync')) {
        failed = true
        return json(
          {
            error: {
              code: 'SYNC_FAILED',
              message: 'the repository could not be fetched (not_found)',
            },
          },
          409,
        )
      }
      if (failed && url.pathname.endsWith('/repo') && (init?.method ?? 'GET') === 'GET') {
        return json({
          ...boundRepo,
          lastSync: {
            ok: false,
            changed: 0,
            issues: 0,
            syncedAt: '2026-12-01T01:00:00Z',
            reason: 'not_found',
          },
        })
      }
      return repoSettings(url, init, 'data')
    })
    const page = await mountApp('/projects/shop/settings?tab=repo', queryClient)
    try {
      await vi.waitFor(() => expect(lastSyncLine(page)).toContain('2026-11-30'))
      expect(lastSyncLine(page)).toContain('变更 6 个文件')
      const button = page.findAll('button').find((item) => item.text() === '立即同步')
      await button?.trigger('click')
      await flushPromises()
      await vi.waitFor(() => expect(lastSyncLine(page)).toContain('2026-12-01'))
      const line = lastSyncLine(page)
      expect(line).toContain('找不到仓库或分支：检查地址和分支名')
      expect(line).not.toContain('变更')
      expect(line).not.toContain('规范问题')
      expect(line).not.toContain('not_found')
      expect(page.text()).toContain('仓库没有拉取成功')
    } finally {
      page.unmount()
      queryClient.clear()
    }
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
    const copySecret = wrapper.findAll('button').find((button) => button.text() === '复制')
    expect(copySecret?.classes()).not.toContain('bg-primary')
    const saved = calls.find((call) => call.method === 'PUT' && call.path.endsWith('/repo'))
    expect(saved?.body).toContain('https://example.com/shop.git')
    expect(saved?.body).toContain('shop-token-not-real')
    expect(saved?.body).not.toContain('whsec-example')

    const dismiss = wrapper.findAll('button').find((button) => button.text() === '我已保存，关闭')
    expect(dismiss?.classes()).toContain('bg-primary')
    await dismiss?.trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="confirm-action"]')).toBeNull()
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

  it('asks before dismissing a webhook secret from the corner, Escape, or the mask', async () => {
    stubFetch((url, init) => repoSettings(url, init, 'empty'))
    const wrapper = await mountApp('/projects/shop/settings?tab=repo')
    await vi.waitFor(() => wrapper.get('#repo-url'))
    await wrapper.get('#repo-url').setValue('https://example.com/shop.git')
    await wrapper
      .get('#repo-url')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="webhook-secret"]').text()).toBe('whsec-example'),
    )
    await expectGuardedClose(wrapper, '这是仅此一次的密钥', '关掉后就再也看不到这个密钥。')
    expect(wrapper.get('[data-testid="webhook-secret"]').text()).toBe('whsec-example')
    const saved = [
      ...overlayPanel(wrapper.element, '这是仅此一次的密钥').querySelectorAll('button'),
    ].find((item) => item.textContent?.trim() === '我已保存，关闭')
    expect(saved?.classList.contains('bg-danger')).toBe(false)
    wrapper.unmount()
  })

  it('keeps status editable and the agent list readable when the project is paused', async () => {
    const paused = { ...project, status: 'paused', allowedActions: ['status'] }
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [paused], total: 1 })
      if (url.pathname === '/api/projects/shop' && (!init?.method || init.method === 'GET')) {
        return json(paused)
      }
      if (url.pathname === '/api/projects/shop/members') {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-0000000000b1',
              kind: 'human',
              userId: me.id,
              name: '林夏',
              role: 'manager',
              status: 'active',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname === '/api/projects/shop/agents') {
        return json({
          items: [
            { ...waiting, grants: { editProject: true }, effectiveGrants: { editProject: false } },
          ],
          total: 1,
        })
      }
      if (url.pathname === '/api/projects/shop/phases') return json([])
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/settings')
    await vi.waitFor(() => wrapper.get('#project-status'))
    expect(wrapper.get('[data-testid="project-readonly"]').text()).toContain('项目已暂停，只读')
    expect((wrapper.get('#project-name').element as HTMLInputElement).disabled).toBe(true)
    expect((wrapper.get('#project-status').element as HTMLSelectElement).disabled).toBe(false)
    expect(wrapper.findAll('button').some((button) => button.text() === '保存')).toBe(true)
    wrapper.unmount()

    const agents = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => expect(agents.text()).toContain('Claude'))
    expect(agents.findAll('button').some((button) => button.text() === '添加代理')).toBe(false)
    expect(agents.findAll('button').some((button) => button.text() === '吊销')).toBe(false)
    expect(agents.text()).toContain('已配置 1 项，当前生效 0 项')
    await agents
      .findAll('button')
      .find((b) => b.text().includes('代理权限'))!
      .trigger('click')
    await vi.waitFor(() => expect(agents.text()).toContain('权限配置只读'))
    expect(agents.get('input[name="editProject"]').attributes('disabled')).toBeDefined()
    expect(agents.text()).not.toContain('确认保存权限')
    agents.unmount()
  })
})

describe('delegated member onboarding', () => {
  it('only submits the displayed preview and keeps the sheet when it goes stale', async () => {
    const postedImports: string[] = []
    const row = {
      line: 1,
      action: 'onboard',
      name: '林夏',
      email: 'lin@example.com',
      role: 'tester',
    }
    const plan = {
      items: [row, { line: 2, email: 'bad', action: 'invalid_email' }],
      previewId: 'check-1',
      count: 1,
      committed: false,
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/members/setup')) return json({ requests: [], initial: [] })
      if (url.pathname.endsWith('/members/preview')) {
        expect(posted(init)).toContain('"defaultRole":"tester"')
        return json(plan)
      }
      if (url.pathname.endsWith('/members/import')) {
        postedImports.push(posted(init))
        if (postedImports.length === 1)
          return json({ error: { code: 'CONFLICT', message: 'stale' } }, 409)
        return json({ ...plan, committed: true, handoff: '/settings' })
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=members')
    const button = (name: string) => wrapper.findAll('button').find((b) => b.text() === name)
    await vi.waitFor(() => expect(button('批量添加成员')).toBeDefined())
    await button('批量添加成员')?.trigger('click')
    expect(button('核对名单')?.attributes('disabled')).toBeDefined()
    await wrapper.get('#import-role').setValue('tester')
    await wrapper.get('#import-text').setValue('林夏\tlin@example.com\n小红,bad')
    await button('核对名单')?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('将添加 1 人 · 跳过 1 行'))
    expect(wrapper.text()).toContain('检查邮箱或列格式')
    expect(postedImports).toHaveLength(0)
    await button('确认添加 1 人')?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('名单已变化'))
    expect(wrapper.get('#import-text').element).toHaveProperty(
      'value',
      '林夏\tlin@example.com\n小红,bad',
    )
    await button('核对名单')?.trigger('click')
    await vi.waitFor(() => expect(button('确认添加 1 人')).toBeDefined())
    await button('确认添加 1 人')?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('已添加 1 人'))
    expect(postedImports).toEqual(['{"previewId":"check-1"}', '{"previewId":"check-1"}'])
    expect(button('确认添加 1 人')).toBeUndefined()
    wrapper.unmount()
  })

  it('shows inactive grants separately and never clears them on unrelated edits', async () => {
    const patches: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/agents')) {
        return json({
          items: [
            {
              ...waiting,
              grants: { deleteBugs: true, editProject: true },
              effectiveGrants: { deleteBugs: false, editProject: true },
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/grants')) {
        patches.push(posted(init))
        return json({})
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => expect(wrapper.text()).toContain('已配置 2 项，当前生效 1 项'))
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('代理权限'))!
      .trigger('click')
    const checkbox = (key: string) => wrapper.get(`[data-overlay] input[name="${key}"]`)
    await vi.waitFor(() => expect(checkbox('editProject').element).toBeDefined())
    expect(checkbox('editProject').element.closest('label')?.textContent).not.toContain('未生效')
    const setup = wrapper.get('[data-overlay] input[aria-label="全选项目与计划"]')
    expect(setup.element).toHaveProperty('indeterminate', true)
    await setup.setValue(true)
    expect(setup.element).toHaveProperty('indeterminate', false)
    expect(checkbox('addMembers').element).toHaveProperty('checked', true)
    expect(checkbox('cancelTasks').element).toHaveProperty('checked', false)
    await setup.setValue(false)
    expect(checkbox('editProject').element).toHaveProperty('checked', false)
    await checkbox('manageVersions').setValue(true)
    expect(setup.element).toHaveProperty('indeterminate', true)
    expect(patches).toHaveLength(0)
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('删除与停用'))!
      .trigger('click')
    expect((checkbox('deleteBugs').element as HTMLInputElement).checked).toBe(true)
    expect(checkbox('deleteBugs').element.closest('label')?.textContent).toContain('未生效')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('确认保存权限'))!
      .trigger('click')
    await vi.waitFor(() => expect(patches).toHaveLength(1))
    expect(JSON.parse(patches[0]!)).toEqual({ editProject: false, manageVersions: true })
    wrapper.unmount()
  })

  it('lets a project manager delegate only project permissions', async () => {
    const patches: string[] = []
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json({ ...me, isAdmin: false })
      if (url.pathname.endsWith('/grants')) {
        patches.push(posted(init))
        return json({})
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=agents')
    await vi.waitFor(() => expect(wrapper.text()).toContain('代理权限 · 0/26'))
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('代理权限'))
      ?.trigger('click')
    const check = (key: string) => wrapper.get(`[data-overlay] input[name="${key}"]`)
    await vi.waitFor(() => expect(check('createUsers').attributes('disabled')).toBeDefined())
    expect(check('editDepartments').attributes('disabled')).toBeDefined()
    expect(check('editUsers').attributes('disabled')).toBeDefined()
    const people = wrapper.get('[data-overlay] input[aria-label="全选成员与组织"]')
    await people.setValue(true)
    expect(people.element).toHaveProperty('checked', true)
    expect(people.element).toHaveProperty('indeterminate', false)
    expect(check('editRoles').element).toHaveProperty('checked', true)
    for (const key of ['createUsers', 'editUsers', 'editDepartments'])
      expect(check(key).element).toHaveProperty('checked', false)
    for (const key of ['cancelTasks', 'closeBugs', 'closeRequirements', 'addMembers', 'importBugs'])
      await check(key).setValue(true)
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('删除与停用'))
      ?.trigger('click')
    await vi.waitFor(() => expect(check('disableUsers').attributes('disabled')).toBeDefined())
    expect(check('deleteDepartments').attributes('disabled')).toBeDefined()
    expect(wrapper.findAll('[data-overlay] input[type="checkbox"]')).toHaveLength(9)
    await check('deleteRequirements').setValue(true)
    await check('deleteBugModules').setValue(true)
    await check('deleteAttachments').setValue(true)
    await check('deleteAttachments').setValue(false)
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '确认保存权限')
      ?.trigger('click')
    await vi.waitFor(() => expect(patches).toHaveLength(1))
    expect(JSON.parse(patches[0]!)).toEqual({
      cancelTasks: true,
      closeBugs: true,
      closeRequirements: true,
      importBugs: true,
      addMembers: true,
      editRoles: true,
      deleteRequirements: true,
      deleteBugModules: true,
    })
    wrapper.unmount()
  })

  it('requires explicit web confirmation before issuing passwords or applying removal', async () => {
    const changes: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/members/setup'))
        return json({
          requests: [
            {
              id: 'review',
              agent: '助手',
              email: ada.email,
              name: ada.name,
              currentRole: 'developer',
              role: 'developer',
              disable: true,
              stale: false,
            },
          ],
          initial: [{ email: ada.email, id: ada.userId, name: ada.name }],
        })
      if (url.pathname.endsWith('/members/requests/review')) {
        changes.push(posted(init))
        return json({ status: 'approved' })
      }
      if (url.pathname.endsWith('/members/initial-passwords')) {
        changes.push(posted(init))
        return json([{ email: ada.email, password: 'sample-once' }])
      }
      return settings(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/settings?tab=members')
    const button = (name: string) => wrapper.findAll('button').find((b) => b.text() === name)
    await vi.waitFor(() => expect(wrapper.text()).toContain('停用项目成员'))
    await button('确认变更')?.trigger('click')
    expect(changes).toHaveLength(0)
    await confirmButton('confirm-action').trigger('click')
    await vi.waitFor(() => expect(changes).toEqual(['{"approve":true}']))
    await flushPromises()
    await button('领取初始密码')?.trigger('click')
    expect(changes).toHaveLength(1)
    await confirmButton('confirm-action').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('sample-once'))
    expect(changes[1]).toBe(JSON.stringify({ ids: [ada.userId] }))
    const close = wrapper.findAll('[data-overlay] button').at(-1)
    await close?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).not.toContain('sample-once'))
    wrapper.unmount()
  })
})
