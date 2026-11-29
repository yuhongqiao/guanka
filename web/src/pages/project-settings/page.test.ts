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
