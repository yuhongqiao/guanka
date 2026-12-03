import { DOMWrapper, flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { confirmButton, json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: 'p', code: 'shop', name: '门店', myRole: 'tester' }

const runCase = {
  case: 'C-1',
  title: '能退货',
  requirement: 'REQ-001',
  result: 'fail',
  actual: '按钮没反应',
  precondition: '已登录',
  steps: [{ action: '点退货', expected: '出现表单' }],
  allowedActions: ['record', 'file_bug'],
}

const pendingCase = {
  case: 'C-2',
  title: '能看记录',
  requirement: 'REQ-001',
  result: 'pending',
  steps: [{ action: '打开记录', expected: '看到列表' }],
  allowedActions: ['record'],
}

const skippedCase = {
  case: 'C-3',
  title: '能打印',
  requirement: 'REQ-001',
  result: 'skipped',
  actual: '这版不测打印',
  steps: [{ action: '点打印', expected: '出纸' }],
  allowedActions: ['record'],
}

const blockedCase = {
  case: 'C-4',
  title: '能对账',
  requirement: 'REQ-001',
  result: 'blocked',
  actual: '对账接口没开',
  steps: [{ action: '点对账', expected: '对上' }],
  allowedActions: ['record'],
}

const run = {
  id: 't1',
  code: 'TR-1',
  name: '第一轮',
  version: 'v1.0',
  ownerId: 'u1',
  ownerName: 'Ada',
  status: 'in_progress',
  total: 2,
  executed: 1,
  passed: 0,
  failed: 1,
  blocked: 0,
  skipped: 0,
  pending: 1,
  passRate: 0,
  allowedActions: ['edit', 'add', 'record'],
  cases: [runCase, pendingCase, skippedCase, blockedCase],
  updatedAt: '2026-11-30T00:00:00Z',
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements'))
    return json({ items: [{ id: 'r1', code: 'REQ-001', name: '退货' }], total: 1 })
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/test-runs/TR-1')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error' && (!init?.method || init.method === 'GET')) {
      return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    }
    if (url.pathname.endsWith('/complete'))
      return json({ ...run, status: 'completed', allowedActions: [] })
    if (url.pathname.endsWith('/bug'))
      return json({
        ...run,
        cases: [{ ...runCase, bug: 'BUG-1', allowedActions: ['record'] }, pendingCase],
      })
    if (url.pathname.endsWith('/results') || url.pathname.endsWith('/cases')) return json(run)
    if (mode === 'empty') return json({ ...run, cases: [], total: 0, allowedActions: ['add'] })
    return json(run)
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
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

describe('test run page', () => {
  it('shows loading, an empty run, and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(empty.text()).toContain('先加入用例'))
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()
  })

  it('does not default a result, files a bug, and saves the next case', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('出现表单'))
    expect(wrapper.text()).toContain('已登录')
    expect(wrapper.find('input[name="result"]:checked').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('标为已完成')
    expect(wrapper.text()).toContain('0% · 跳过 0 · 未执行 1')
    const cases = wrapper.get('[data-testid="run-cases"]')
    expect(cases.text()).toContain('这版不测打印')
    expect(cases.text()).toContain('对账接口没开')
    expect(cases.text()).not.toContain('按钮没反应')

    await wrapper.get('[data-testid="file-saved"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('1、2 级会挡测试关')
    expect(wrapper.get('[data-testid="confirm-bug"]').attributes('disabled')).toBeDefined()
    await submit(wrapper, 'confirm-bug')
    const early = vi.mocked(fetch)
    expect(
      early.mock.calls.some((call) =>
        String(call[0] instanceof Request ? call[0].url : call[0]).includes('/cases/C-1/bug'),
      ),
    ).toBe(false)

    await wrapper.get('input[name="severity"][value="1"]').setValue(true)
    await submit(wrapper, 'confirm-bug')

    await wrapper.get('input[name="result"][value="fail"]').setValue(true)
    await wrapper.get('[data-testid="actual"]').setValue('按钮没反应')
    expect(wrapper.find('[data-testid="file-bug"]').exists()).toBe(true)
    await wrapper.get('[data-testid="file-bug"]').setValue(true)
    await flushPromises()
    expect(wrapper.get('[data-testid="confirm-bug"]').attributes('disabled')).toBeDefined()
    await wrapper.get('input[name="severity"][value="2"]').setValue(true)
    await submit(wrapper, 'confirm-bug')
    await submit(wrapper, 'save-result')

    const fetchMock = vi.mocked(fetch)
    const urls = fetchMock.mock.calls.map((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]),
    )
    expect(urls.some((url) => url.includes('/cases/C-1/bug'))).toBe(true)
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('"severity":1'))).toBe(true)
    expect(
      bodies.some(
        (body) =>
          body.includes('"result":"fail"') &&
          body.includes('"fileBug":true') &&
          body.includes('"severity":2'),
      ),
    ).toBe(true)
    wrapper.unmount()
  })

  it('adds cases and completes the run after a confirm', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/test-runs/TR-1') && (!init?.method || init.method === 'GET')) {
        return json({ ...run, allowedActions: ['edit', 'add', 'record', 'complete'] })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('标为已完成'))

    const add = wrapper.findAll('button').find((button) => button.text() === '加入用例')
    await add?.trigger('click')
    await wrapper.get('[data-testid="add-cases"]').setValue('C-3')
    await submit(wrapper, 'add-cases')

    const done = wrapper.findAll('button').find((button) => button.text() === '标为已完成')
    await done?.trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()

    const fetchMock = vi.mocked(fetch)
    const urls = fetchMock.mock.calls.map((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]),
    )
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('C-3'))).toBe(true)
    expect(urls.some((url) => url.includes('/test-runs/TR-1/complete'))).toBe(true)
    wrapper.unmount()
  })

  it('keeps case order, shows the last result, and stops on the last case', async () => {
    const doneCase = {
      case: 'C-2',
      title: '能看金额',
      result: 'fail',
      actual: '金额不对',
      executedAt: '2026-12-03T08:00:00Z',
      executorKind: 'agent',
      executorName: '助手',
      executorOwner: 'Ada',
      bug: 'BUG-9',
      steps: [{ action: '看金额', expected: '对得上' }],
      allowedActions: ['record'],
    }
    const laterCase = {
      case: 'C-10',
      title: '能打印',
      result: 'pass',
      actual: '出纸了',
      executedAt: '2026-12-03T09:00:00Z',
      executorKind: 'human',
      executorName: '测试',
      steps: [{ action: '点打印', expected: '出纸' }],
      allowedActions: ['record'],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/test-runs/TR-1') && (!init?.method || init.method === 'GET')) {
        return json({
          ...run,
          pending: 0,
          allowedActions: ['edit', 'add', 'record', 'complete'],
          cases: [doneCase, laterCase],
        })
      }
      if (url.pathname.endsWith('/results')) return json(run)
      return page(url, init, 'data')
    })
    const ordered = await mountApp('/projects/shop/test-runs/TR-1?case=C-10')
    await vi.waitFor(() =>
      expect(ordered.get('[data-testid="run-current"]').text()).toContain('C-10'),
    )
    const list = ordered.get('[data-testid="run-cases"]').text()
    expect(list.indexOf('C-2')).toBeLessThan(list.indexOf('C-10'))
    expect(ordered.get('[data-testid="run-cases"] .pill').classes()).toContain('whitespace-nowrap')
    expect(ordered.get('[data-testid="run-current"]').text()).toContain('重新执行')
    expect(ordered.find('input[name="result"]:checked').exists()).toBe(false)
    ordered.unmount()

    const current = await mountApp('/projects/shop/test-runs/TR-1?case=C-2')
    await vi.waitFor(() =>
      expect(current.get('[data-testid="last-result"]').text()).toContain('金额不对'),
    )
    const last = current.get('[data-testid="last-result"]')
    expect(last.text()).toContain('失败')
    expect(last.text()).toContain('AI（助手·Ada）')
    expect(last.get('a').attributes('href')).toBe('/projects/shop/bugs/BUG-9')
    expect(current.get('[data-testid="run-current"]').text()).toContain('重新执行')
    expect(current.get('[data-testid="run-cases"]').text()).not.toContain('金额不对')
    current.unmount()

    const finished = await mountApp('/projects/shop/test-runs/TR-1?case=C-10')
    await vi.waitFor(() =>
      expect(finished.get('[data-testid="run-done"]').text()).toBe('都执行完了'),
    )
    expect(finished.text()).toContain('标为已完成')
    expect(finished.find('[data-testid="save-result"]').exists()).toBe(false)
    finished.unmount()
  })

  it('requires an actual result for a failure and shows the picked severity', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/results')) {
        return json({ error: { code: 'REASON_REQUIRED', message: 'reason' } }, 422)
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/test-runs/TR-1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('出现表单'))
    await wrapper.get('input[name="result"][value="fail"]').setValue(true)
    expect(wrapper.get('[data-testid="fail-actual"]').text()).toContain(
      '失败要写实际结果，开发才知道哪里不对。',
    )
    expect(wrapper.text()).toContain('必填')
    expect(wrapper.get('[data-testid="save-result"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="actual"]').setValue('按钮没反应')
    await wrapper.get('[data-testid="file-bug"]').setValue(true)
    await wrapper.get('input[name="severity"][value="2"]').setValue(true)
    await submit(wrapper, 'confirm-bug')
    expect(wrapper.text()).toContain('（2 严重）')
    expect(wrapper.text()).toContain('改')
    await submit(wrapper, 'save-result')
    await flushPromises()
    expect(wrapper.text()).not.toContain('请填写理由')
    expect(wrapper.get('[data-testid="fail-actual"]').text()).toContain(
      '失败要写实际结果，开发才知道哪里不对。',
    )
    await wrapper.get('[data-testid="actual"]').setValue('改了一下')
    await flushPromises()
    expect(wrapper.text()).not.toContain('请填写理由')
    wrapper.unmount()
  })
})
