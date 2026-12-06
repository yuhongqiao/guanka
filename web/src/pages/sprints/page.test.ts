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
          items: [
            { id: '00000000-0000-0000-0000-0000000000v1', code: 'v1.0', status: 'open' },
            { id: '00000000-0000-0000-0000-0000000000v0', code: 'v0.9', status: 'closed' },
          ],
          total: 2,
        })
      }
      if (url.pathname.endsWith('/settings/methodology')) return json({ sprintDays: 7 })
      if (url.pathname.endsWith('/sprints') && init?.method === 'POST') return json(sprint)
      if (url.pathname.endsWith('/sprints')) {
        return json({
          items: [
            sprint,
            {
              ...sprint,
              id: '00000000-0000-0000-0000-0000000000s2',
              code: 'S2',
              name: 'S2',
              goal: '',
            },
          ],
          total: 2,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第一周'))
    expect(wrapper.text()).toContain('v1.0')
    expect(
      wrapper.get('a[href="/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1"]').text(),
    ).toBe('S1 第一周')
    expect(
      wrapper.get('a[href="/projects/shop/sprints/00000000-0000-0000-0000-0000000000s2"]').text(),
    ).toBe('S2')
    expect(wrapper.text()).toContain('0 / 1')
    const open = wrapper.findAll('button').find((button) => button.text() === '新建迭代')
    await open?.trigger('click')
    await vi.waitFor(() => wrapper.get('input[name="name"]'))
    expect(wrapper.get('[data-testid="sprint-dates-hint"]').text()).toContain('（7 天）')
    const version = wrapper.get('#sprint-version')
    expect(version.text()).toContain('v1.0')
    expect(version.text()).not.toContain('v0.9')
    expect(version.text()).not.toContain('全部')
    expect(version.text()).not.toContain('不指定')
    await wrapper.get('input[name="name"]').setValue('第二周')
    const create = wrapper.find('button[form="create-sprint"]')
    await create.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    const sent = fetchMock.mock.calls.find((call) => {
      const input = call[0]
      const url = input instanceof Request ? input.url : String(input)
      const method = input instanceof Request ? input.method : call[1]?.method
      return url.endsWith('/sprints') && method === 'POST'
    })
    expect(sent).toBeTruthy()
    const input = sent?.[0]
    const raw =
      input instanceof Request
        ? await input.clone().text()
        : typeof sent?.[1]?.body === 'string'
          ? sent[1].body
          : '{}'
    const posted = JSON.parse(raw) as { version?: string }
    expect(posted.version).toBe('v1.0')
  })
})
