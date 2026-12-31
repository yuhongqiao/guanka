import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { confirmButton, me, mountApp } from '@/test/mount'

const otherId = '00000000-0000-0000-0000-000000000002'
const parent = {
  id: '00000000-0000-0000-0000-0000000000d1',
  name: '研发',
  sortOrder: 0,
  userCount: 0,
}
const child = {
  id: '00000000-0000-0000-0000-0000000000d2',
  name: '前端',
  parentId: parent.id,
  sortOrder: 1,
  userCount: 1,
}

function install(answer: (url: URL, method: string) => Response | Promise<Response>) {
  const seen: { url: string; method: string; body: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : new Request(String(input), init)
      const body =
        request.method === 'GET' || request.method === 'HEAD' ? '' : await request.clone().text()
      seen.push({ url: request.url, method: request.method, body })
      return answer(new URL(request.url), request.method)
    }),
  )
  return seen
}

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

describe('departments page', () => {
  it('shows loading, an empty tree, an error, and a department with its people', async () => {
    install((url) => {
      if (url.pathname === '/api/departments') return new Promise<Response>(() => {})
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/org/departments')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/org/departments')
    await vi.waitFor(() =>
      expect(empty.text()).toContain('部门按上下级列在这里，记下负责人和人数。先建一个部门。'),
    )
    expect(empty.text()).toContain('新建部门')
    empty.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me')
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      return json({ items: [], total: 0 })
    })
    const closed = await mountApp('/org/departments')
    await vi.waitFor(() => expect(closed.text()).toContain('请管理员新建'))
    expect(closed.text()).not.toContain('先建一个部门')
    expect(closed.findAll('button').some((item) => item.text() === '新建部门')).toBe(false)
    closed.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me')
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      if (url.pathname === '/api/departments') return json({ items: [parent] })
      if (url.pathname.endsWith('/members')) return json({ items: [] })
      return json({ items: [], total: 0 })
    })
    const reader = await mountApp('/org/departments')
    await vi.waitFor(() => expect(reader.text()).toContain('研发'))
    expect(reader.text()).not.toContain('新建部门')
    const only = reader.findAll('button').find((item) => item.text().includes('研发'))
    await only!.trigger('click')
    await flushPromises()
    expect(reader.text()).toContain('请管理员添加用户')
    expect(reader.text()).not.toContain('去添加用户')
    reader.unmount()

    install((url) => {
      if (url.pathname === '/api/departments') {
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/org/departments')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/members')) {
        if (url.pathname.includes(parent.id)) return json({ items: [] })
        return json({
          items: [
            {
              id: otherId,
              name: 'Bea',
              email: 'bea@example.com',
              globalRole: 'user',
              status: 'active',
            },
          ],
        })
      }
      if (url.pathname === '/api/departments') return json({ items: [parent, child] })
      return json({ items: [], total: 0 })
    })
    const data = await mountApp('/org/departments')
    await vi.waitFor(() => expect(data.text()).toContain('研发'))
    expect(data.text()).toContain('负责人')
    expect(data.text()).toContain('人数')
    expect(data.find('.bg-white table').exists()).toBe(true)
    expect(data.text()).toContain('0 人')
    expect(data.text()).toContain('1 人')
    const childButton = data.findAll('button').find((item) => item.text().includes('前端'))
    expect(childButton?.attributes('style')).toContain('padding-left: 16px')
    expect(childButton?.attributes('title')).toBe('前端')
    await childButton!.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('bea@example.com'))
    expect(data.text()).not.toContain('删除')
    const parentButton = data.findAll('button').find((item) => item.text().includes('研发'))
    await parentButton!.trigger('click')
    await flushPromises()
    expect(data.text()).toContain('这个部门还没有人。')
    expect(data.text()).toContain('去添加用户')
    expect(data.text()).toContain('新建下级部门')
    expect(data.findAll('button').some((item) => item.text() === '删除')).toBe(false)
    data.unmount()
  })

  it('creates a department, saves it, and deletes an empty one after confirmation', async () => {
    const seen = install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'POST' && url.pathname === '/api/departments') {
        if (seen.filter((call) => call.method === 'POST').length === 1) {
          return json({ error: { code: 'STATUS_NOT_ALLOWED', message: 'deep' } }, 409)
        }
        return json({ ...parent, name: '市场' })
      }
      if (method === 'PATCH') return json({ ...parent, name: '平台' })
      if (method === 'DELETE') {
        if (seen.filter((call) => call.method === 'DELETE').length === 1) {
          return json(
            {
              error: { code: 'DEPARTMENT_IN_USE', message: 'a project still uses this department' },
            },
            409,
          )
        }
        return new Response(null, { status: 204 })
      }
      if (url.pathname === '/api/departments') return json({ items: [parent] })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/org/departments')
    await vi.waitFor(() => expect(wrapper.text()).toContain('研发'))
    const create = wrapper.findAll('button').find((item) => item.text() === '新建部门')
    await create!.trigger('click')
    await flushPromises()
    expect(wrapper.get('label[for="department-name"]').attributes('for')).toBe('department-name')
    expect(wrapper.get('#department-name').attributes('id')).toBe('department-name')
    const name = wrapper.get('input[name="name"]')
    await name.setValue('市场')
    await name.element
      .closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.text()).toContain('当前状态不允许这个操作')

    await name.setValue('市场')
    await name.element
      .closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(seen.some((call) => call.method === 'POST' && call.body.includes('市场'))).toBe(true)

    const tree = wrapper.findAll('button').find((item) => item.text().includes('研发'))
    await tree!.trigger('click')
    await flushPromises()
    await wrapper.get('input[name="name"]').setValue('平台')
    await wrapper
      .get('input[name="name"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(seen.some((call) => call.method === 'PATCH' && call.body.includes('平台'))).toBe(true)

    const remove = wrapper.findAll('button').find((item) => item.text() === '删除')
    expect(
      wrapper
        .get('.overlay-foot')
        .findAll('button')
        .map((item) => item.text()),
    ).toEqual(['删除', '新建下级部门', '取消', '保存'])
    await remove!.trigger('click')
    await vi.waitFor(() => expect(document.body.textContent).toContain('删除部门“研发”？'))
    await confirmButton('confirm-cancel').trigger('click')
    await flushPromises()
    expect(seen.some((call) => call.method === 'DELETE')).toBe(false)
    await remove!.trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('仍有项目关联此部门')
    await remove!.trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    expect(
      seen.filter((call) => call.method === 'DELETE' && call.url.includes(parent.id)),
    ).toHaveLength(2)
    wrapper.unmount()
  })
})
