import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const member = {
  id: '00000000-0000-0000-0000-0000000000d1',
  kind: 'user',
  userId: '00000000-0000-0000-0000-0000000000d1',
  name: '开发',
  role: 'developer',
  status: 'active',
}

const bug = {
  id: '00000000-0000-0000-0000-0000000000b1',
  code: 'BUG-1',
  title: '打不开',
  severity: 2,
  priority: 1,
  kind: 'code',
  status: 'active',
  rowVersion: 1,
  steps: '见 <script>alert(1)</script>',
  stepsHtml: '<p>点两下</p>',
  activations: 0,
  reporterKind: 'user',
  reporterName: 'Ada',
  requirement: 'REQ-001',
  sourceCase: 'C-1',
  version: 'v1.0',
  sprint: 'S1',
  updatedAt: '2026-11-28T00:00:00Z',
  createdAt: '2026-11-28T00:00:00Z',
  allowedActions: ['edit', 'assign', 'resolve', 'close', 'reactivate'],
}

function page(url: URL, init: RequestInit | undefined, mode: 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/members')) return json({ items: [member], total: 1 })
  if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/attachments')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/comments')) {
    if (init?.method === 'POST') {
      return json({
        id: 'c1',
        body: '看过了',
        authorName: 'Ada',
        authorKind: 'user',
        createdAt: '2026-11-28T02:00:00Z',
      })
    }
    return json({ items: [], total: 0 })
  }
  if (url.pathname.endsWith('/activity')) {
    return json({
      items: [
        {
          id: 'a1',
          action: 'bug.reported',
          actorName: 'Ada',
          actorKind: 'user',
          createdAt: '2026-11-28T01:00:00Z',
          objectType: 'bug',
          label: 'BUG-1 打不开',
        },
      ],
      total: 1,
    })
  }
  if (url.pathname.includes('/bugs/BUG-1')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error' && (!init?.method || init.method === 'GET')) {
      return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    }
    return json(bug)
  }
  if (url.pathname.endsWith('/bugs')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

async function requestText(call: unknown[]) {
  const init = call[1] as RequestInit | undefined
  if (typeof init?.body === 'string') return init.body
  const input = call[0]
  if (input instanceof Request) return input.clone().text()
  return ''
}

async function click(wrapper: Awaited<ReturnType<typeof mountApp>>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  await button?.trigger('click')
  await flushPromises()
}

async function clickFoot(wrapper: Awaited<ReturnType<typeof mountApp>>, text: string) {
  const button = wrapper
    .findAll('[data-overlay] .overlay-foot button')
    .find((item) => item.text() === text)
  expect(button, text).toBeTruthy()
  await button!.trigger('click')
  await flushPromises()
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('bug page', () => {
  it('shows loading and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    await click(failed, '重试')
    failed.unmount()
  })

  it('shows the bug and runs every action', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(wrapper.text()).toContain('点两下')
    expect(wrapper.get('[data-testid="bug-sprint"]').text()).toContain('v1.0 S1')
    expect(wrapper.html()).not.toContain('<script')
    expect(wrapper.get('a[href="/projects/shop/cases/C-1"]').text()).toBe('C-1')
    expect(wrapper.text()).toContain('提了缺陷')

    await click(wrapper, '编辑缺陷')
    await wrapper.get('[data-testid="bug-title"]').setValue('改过')
    await clickFoot(wrapper, '保存')

    await click(wrapper, '指派')
    await wrapper.get('[data-testid="assign-person"]').setValue(`user:${member.userId}`)
    await clickFoot(wrapper, '指派')

    await click(wrapper, '解决')
    await wrapper.get('[data-testid="resolve-kind"]').setValue('duplicate')
    await flushPromises()
    expect(wrapper.text()).toContain('重复的缺陷')
    await wrapper.get('[data-testid="resolve-kind"]').setValue('fixed')
    await clickFoot(wrapper, '解决')

    await click(wrapper, '关闭')
    expect(wrapper.text()).toContain('关闭后表示已经验证。如果问题还在，可以再激活。')
    await clickFoot(wrapper, '关闭')

    await click(wrapper, '重新激活')
    await wrapper.get('[data-testid="reactivate-reason"]').setValue('又出现了')
    await clickFoot(wrapper, '重新激活')

    const label = wrapper.get('label[for="bug-comment"]')
    expect(label.classes()).toContain('sr-only')
    expect(label.attributes('for')).toBe('bug-comment')
    expect(label.text()).toBe('评论')
    await wrapper.get('[data-testid="comment-body"]').setValue('看过了')
    expect(
      wrapper
        .find('#comment-body, [data-testid="comment-body"]')
        .element.closest('form')
        ?.querySelector('button')?.textContent,
    ).toContain('发送')
    await click(wrapper, '发送')

    const fetchMock = vi.mocked(fetch)
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('改过'))).toBe(true)
    expect(bodies.some((body) => body.includes(member.userId))).toBe(true)
    expect(bodies.some((body) => body.includes('fixed'))).toBe(true)
    expect(bodies.some((body) => body.includes('又出现了'))).toBe(true)
    expect(bodies.some((body) => body.includes('bug:BUG-1') && body.includes('看过了'))).toBe(true)
    expect(wrapper.text()).toContain('已保存')
    expect(wrapper.text()).toContain('已指派')
    expect(wrapper.text()).toContain('已解决')
    expect(wrapper.text()).toContain('已关闭')
    expect(wrapper.text()).toContain('已重新激活')
    expect(wrapper.text()).toContain('已评论')
  })

  it('names an AI that resolved the bug the same way as a person', async () => {
    stubFetch((url, init) => {
      if (url.pathname.includes('/bugs/BUG-1')) {
        return json({
          ...bug,
          status: 'resolved',
          resolverKind: 'agent',
          resolverName: '助手',
          resolverOwner: 'Ada',
          closerName: '复核助手',
          closerKind: 'agent',
          closerOwner: 'Lin',
          resolvedAt: '2026-12-03T08:00:00Z',
        })
      }
      return page(url, init, 'data')
    })
    const agent = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() =>
      expect(agent.get('[data-testid="bug-resolver"]').text()).toContain('AI（助手·Ada）'),
    )
    expect(agent.text()).toContain('AI（复核助手·Lin）')
    agent.unmount()

    stubFetch((url, init) => {
      if (url.pathname.includes('/bugs/BUG-1')) {
        return json({
          ...bug,
          status: 'resolved',
          resolverKind: 'human',
          resolverName: '开发',
          resolvedAt: '2026-12-03T08:00:00Z',
        })
      }
      return page(url, init, 'data')
    })
    const person = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() =>
      expect(person.get('[data-testid="bug-resolver"]').text()).toContain('开发'),
    )
    expect(person.get('[data-testid="bug-resolver"]').text()).not.toContain('AI（')
    person.unmount()
  })

  it('names an AI in a comment and in the history', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/comments')) {
        return json({
          items: [
            {
              id: 'c1',
              body: '看过了',
              authorName: '开发助手',
              authorKind: 'agent',
              ownerName: '林夏',
              createdAt: '2026-11-28T02:00:00Z',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/activity')) {
        return json({
          items: [
            {
              id: 'a1',
              action: 'bug.reported',
              actorName: '开发助手',
              actorKind: 'agent',
              ownerName: '林夏',
              createdAt: '2026-11-28T01:00:00Z',
              objectType: 'bug',
              label: 'BUG-1 打不开',
            },
          ],
          total: 1,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('看过了'))
    expect(wrapper.find('[data-testid="comments-empty"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('AI（开发助手·林夏）')
    expect(wrapper.text()).toContain('提了缺陷')
    const named = wrapper.findAll('*').filter((item) => item.text() === 'AI（开发助手·林夏）')
    expect(named.length).toBeGreaterThanOrEqual(2)
    wrapper.unmount()
  })

  it('hides the comment box when the project is closed or the viewer is a guest', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, init, 'data')
    })
    const closed = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() =>
      expect(closed.get('[data-testid="comments-empty"]').text()).toBe('还没有评论。'),
    )
    expect(closed.find('[data-testid="comment-body"]').exists()).toBe(false)
    expect(closed.findAll('button').some((button) => button.text() === '发送')).toBe(false)
    closed.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop')
        return json({ ...project, status: 'active', myRole: 'guest' })
      return page(url, init, 'data')
    })
    const guest = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(guest.text()).toContain('打不开'))
    expect(guest.find('[data-testid="comment-body"]').exists()).toBe(false)
    guest.unmount()

    stubFetch((url, init) => page(url, init, 'data'))
    const open = await mountApp('/projects/shop/bugs/BUG-1')
    await vi.waitFor(() => expect(open.find('[data-testid="comment-body"]').exists()).toBe(true))
    expect(open.get('[data-testid="comments-empty"]').text()).toBe('还没有评论。')
    expect(open.findAll('button').some((button) => button.text() === '发送')).toBe(true)
    open.unmount()
  })
})
