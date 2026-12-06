import { DOMWrapper, flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: 'p', code: 'shop', name: '门店', myRole: 'tester' }

const item = {
  id: 'c1',
  code: 'C-1',
  title: '能退货',
  requirement: 'REQ-001',
  kind: 'functional',
  priority: 2,
  status: 'active',
  latestResult: 'fail',
  rowVersion: 1,
  updatedAt: '2026-11-30T00:00:00Z',
  allowedActions: ['edit'],
  precondition: '已登录',
  steps: [{ action: '点退货', expected: '出现表单' }],
  executions: [
    {
      run: 'TR-1',
      result: 'fail',
      actual: '按钮没反应',
      steps: [{ action: '点退货', expected: '出现表单' }],
      bug: 'BUG-1',
      executorName: 'Ada',
    },
  ],
  bugs: ['BUG-1'],
}

function page(url: URL, init: RequestInit | undefined, mode: 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements'))
    return json({ items: [{ id: 'r1', code: 'REQ-001', name: '退货' }], total: 1 })
  if (url.pathname.endsWith('/cases/C-1')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error' && (!init?.method || init.method === 'GET')) {
      return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    }
    return json(init?.method === 'PATCH' ? { ...item, title: '改过' } : item)
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

function ownedForm(element: Element) {
  const control = element as HTMLButtonElement
  return control.form instanceof HTMLFormElement ? control.form : element.closest('form')
}

async function submit(wrapper: Awaited<ReturnType<typeof mountApp>>, testid: string) {
  const form = ownedForm(wrapper.get(`[data-testid="${testid}"]`).element)
  expect(form).toBeInstanceOf(HTMLFormElement)
  await new DOMWrapper(form as HTMLFormElement).trigger('submit')
  await flushPromises()
}

async function requestText(call: unknown[]) {
  const init = call[1] as RequestInit | undefined
  if (typeof init?.body === 'string') return init.body
  const input = call[0]
  if (input instanceof Request) return input.clone().text()
  return ''
}

describe('case page', () => {
  it('shows loading and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/cases/C-1')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/cases/C-1')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()
  })

  it('shows the steps, the linked bug, and saves an edit', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/cases/C-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('能退货'))
    expect(wrapper.text()).toContain('已登录')
    expect(wrapper.text()).toContain('出现表单')
    expect(wrapper.text()).toContain('按钮没反应')
    expect(wrapper.text()).toContain('BUG-1')
    expect(wrapper.find('input[name="result"]').exists()).toBe(false)

    const edit = wrapper.findAll('button').find((button) => button.text() === '编辑用例')
    await edit?.trigger('click')
    await wrapper.get('[data-testid="case-title"]').setValue('改过')
    await submit(wrapper, 'case-save')
    const fetchMock = vi.mocked(fetch)
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('改过') && body.includes('"rowVersion":1'))).toBe(
      true,
    )
    wrapper.unmount()
  })
})
