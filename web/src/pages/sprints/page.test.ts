import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const sprint = {
  id: '00000000-0000-0000-0000-0000000000s1',
  code: 'S1',
  name: '第一周',
  goal: '退货',
  version: 'v1.0',
  status: 'planning',
  startsOn: '2026-11-29',
  endsOn: '2026-12-05',
  done: 0,
  total: 1,
  estimateHours: 5,
  rowVersion: 1,
  reviewNotes: '',
  wentWell: '',
  improve: '',
  actions: '',
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('sprints page', () => {
  it('lists a sprint and creates the next one', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop' && init?.method !== 'POST') return json(project)
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [{ id: '00000000-0000-0000-0000-0000000000v1', code: 'v1.0' }],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/sprints') && init?.method === 'POST') return json(sprint)
      if (url.pathname.endsWith('/sprints')) return json({ items: [sprint], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第一周'))
    expect(wrapper.text()).toContain('0 / 1')
    const open = wrapper.findAll('button').find((button) => button.text() === '新建迭代')
    await open?.trigger('click')
    await vi.waitFor(() => wrapper.get('input[name="name"]'))
    await wrapper.get('input[name="name"]').setValue('第二周')
    const create = wrapper.findAll('button').find((button) => button.text() === '新建')
    await create?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    expect(
      fetchMock.mock.calls.some((call) => {
        const input = call[0]
        const url = input instanceof Request ? input.url : String(input)
        const method = input instanceof Request ? input.method : call[1]?.method
        return url.endsWith('/sprints') && method === 'POST'
      }),
    ).toBe(true)
  })
})
