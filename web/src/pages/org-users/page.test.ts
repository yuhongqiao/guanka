import type { VueWrapper } from '@vue/test-utils'
import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { showWhen } from '@/lib/date'
import { me, mountApp, overlayPanel } from '@/test/mount'

const ada = {
  ...me,
  departmentName: '研发',
  jobTitle: '工程师',
  globalRole: 'admin',
  status: 'active',
  locked: false,
  lastLoginAt: '2026-11-28T01:02:00Z',
}
const other = {
  id: '00000000-0000-0000-0000-000000000002',
  email: 'bea@example.com',
  name: 'Bea',
  isAdmin: false,
  globalRole: 'user',
  status: 'active',
  locked: true,
  departmentName: '研发',
  jobTitle: '测试',
  lastLoginAt: '2026-11-27T00:00:00Z',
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

function setField(wrapper: VueWrapper, name: string, value: string) {
  const node = wrapper.get(`[name="${name}"]`)
  const element = node.element as HTMLInputElement | HTMLTextAreaElement
  element.value = value
  element.dispatchEvent(new Event('input', { bubbles: true }))
  element.dispatchEvent(new Event('change', { bubbles: true }))
}

function submitNamed(wrapper: VueWrapper, name: string) {
  wrapper
    .get(`[name="${name}"]`)
    .element.closest('form')
    ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}

async function clickText(wrapper: VueWrapper, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  expect(button, text).toBeTruthy()
  await button!.trigger('click')
}

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

describe('users page', () => {
  it('shows loading, an empty list, an error, and a page of people', async () => {
    install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/users') return new Promise<Response>(() => {})
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/org/users')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/org/users')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有用户。添加一个人，就能进项目。'))
    expect(empty.text()).toContain('添加用户')
    empty.unmount()

    install((url) => {
      if (url.pathname === '/api/users')
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/org/users')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    await clickText(failed, '重试')
    failed.unmount()

    const seen = install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments') {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-0000000000d1',
              name: '研发',
              sortOrder: 0,
              userCount: 1,
            },
          ],
        })
      }
      if (url.pathname === '/api/users') {
        return json({ items: [ada, other], total: 41 })
      }
      return json({ items: [], total: 0 })
    })
    const data = await mountApp('/org/users?q=a&role=admin&status=active')
    await vi.waitFor(() => expect(data.text()).toContain('Bea'))
    expect(data.text()).toContain('ada@example.com')
    expect(data.text()).toContain('研发')
    expect(data.text()).toContain('工程师')
    expect(data.text()).toContain('系统管理员')
    expect(data.text()).toContain('已锁定')
    expect(data.text()).toContain(showWhen('2026-11-28T01:02:00Z'))
    expect(data.get('input[name="q"]').element).toHaveProperty('value', 'a')
    const selects = data.findAll('select')
    expect((selects[1]?.element as HTMLSelectElement).value).toBe('admin')
    expect((selects[2]?.element as HTMLSelectElement).value).toBe('active')
    expect(data.find(`a[href="/org/users/${other.id}"]`).exists()).toBe(true)
    expect(data.findAll('button').some((item) => item.text() === '停用')).toBe(false)

    await data.get('input[name="q"]').setValue('bea')
    await vi.waitFor(() => expect(seen.some((call) => call.url.includes('q=bea'))).toBe(true))
    await selects[1]!.setValue('manager')
    await vi.waitFor(() =>
      expect(seen.some((call) => call.url.includes('role=manager'))).toBe(true),
    )
    const size = '[data-testid="list-pager"] select'
    await data.get(size).setValue('100')
    await vi.waitFor(() =>
      expect(
        seen.some((call) => call.url.includes('limit=100') && call.url.includes('role=manager')),
      ).toBe(true),
    )
    await data.get(size).setValue('20')
    await vi.waitFor(() => expect(data.find('[aria-label="下一页"]').exists()).toBe(true))
    const next = data.findAll('button').find((item) => item.text() === '下一页')
    await next!.trigger('click')
    await vi.waitFor(() => expect(seen.some((call) => call.url.includes('offset=20'))).toBe(true))
    data.unmount()
  })

  it('adds one user and imports lines', async () => {
    const seen = install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/departments') {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-0000000000d1',
              name: '研发',
              sortOrder: 0,
              userCount: 1,
            },
          ],
        })
      }
      if (method === 'POST' && url.pathname === '/api/users') return json({ ...ada, name: '甲' })
      if (method === 'POST' && url.pathname === '/api/users/batch') {
        return json({
          items: [
            { line: 1, email: 'jia@example.com', ok: true },
            { line: 2, email: 'bad@example.com', ok: false, code: 'BAD_LINE' },
            { line: 3, ok: false, code: 'BAD_LINE' },
            { line: 4, email: 'nope@example.com', ok: false, code: 'DEPARTMENT_NOT_FOUND' },
            { line: 5, email: 'same@example.com', ok: false, code: 'DEPARTMENT_AMBIGUOUS' },
            { line: 6, email: 'old@example.com', ok: false, code: 'ALREADY_EXISTS' },
          ],
        })
      }
      if (url.pathname === '/api/users') return json({ items: [ada, other], total: 2 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/org/users')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Bea'))

    await clickText(wrapper, '添加用户')
    await vi.waitFor(() => expect(wrapper.find('input[name="name"]').exists()).toBe(true))
    setField(wrapper, 'name', '甲')
    setField(wrapper, 'email', 'jia@example.com')
    setField(wrapper, 'password', 'correct-horse-1')
    setField(wrapper, 'job', '工程师')
    setField(wrapper, 'phone', '1')
    submitNamed(wrapper, 'email')
    await flushPromises()
    expect(
      seen.some((call) => call.method === 'POST' && call.body.includes('jia@example.com')),
    ).toBe(true)
    await vi.waitFor(() => expect(wrapper.text()).toContain('已添加 甲'))
    expect(wrapper.text()).toContain('correct-horse-1')
    expect(wrapper.text()).toContain('打开这个人')

    await clickText(wrapper, '批量添加')
    await vi.waitFor(() => expect(wrapper.find('textarea[name="batch-text"]').exists()).toBe(true))
    const fileInput = wrapper.get('input[type="file"]').element
    const file = new File(['甲,jia@example.com,研发\n'], 'people.csv', { type: 'text/csv' })
    Object.defineProperty(fileInput, 'files', { value: [file] })
    fileInput.dispatchEvent(new Event('change'))
    await flushPromises()
    expect(
      (wrapper.get('textarea[name="batch-text"]').element as HTMLTextAreaElement).value,
    ).toContain('jia@example.com')
    setField(wrapper, 'batch-password', 'correct-horse-1')
    submitNamed(wrapper, 'batch-text')
    await flushPromises()
    const dialog = overlayPanel(wrapper.element, '批量添加')
    expect(dialog.textContent).toContain('成功 1 条，失败 5 条')
    expect(dialog.textContent).toContain('第 1 行 jia@example.com 已添加')
    expect(dialog.textContent).toContain(
      '第 2 行 bad@example.com：格式不对，请核对姓名、登录名或邮箱',
    )
    expect(dialog.textContent).toContain('第 3 行：格式不对，请核对姓名、登录名或邮箱')
    expect(dialog.textContent).toContain('第 4 行 nope@example.com：没有这个部门')
    expect(dialog.textContent).toContain(
      '第 5 行 same@example.com：有几个部门叫这个名字，请在用户页单独添加',
    )
    expect(dialog.textContent).toContain('第 6 行 old@example.com：已经存在')
    expect(dialog.textContent).not.toContain('第 3 行 ')
    expect(dialog.querySelector('textarea')).toBeNull()
    expect(
      [...dialog.querySelectorAll('button')].some(
        (item) => item.textContent?.trim() === '批量添加',
      ),
    ).toBe(false)
    const again = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '再加一批',
    )
    again?.click()
    await flushPromises()
    expect((wrapper.get('textarea[name="batch-text"]').element as HTMLTextAreaElement).value).toBe(
      '',
    )
    expect((wrapper.get('#batch-password').element as HTMLInputElement).value).toBe('')
    setField(wrapper, 'batch-text', '甲,jia@example.com,研发')
    setField(wrapper, 'batch-password', 'correct-horse-1')
    submitNamed(wrapper, 'batch-text')
    await flushPromises()
    const finished = overlayPanel(wrapper.element, '批量添加')
    const done = [...finished.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '完成',
    )
    expect(done).toBeTruthy()
    done?.click()
    await flushPromises()
    expect(
      [...wrapper.element.querySelectorAll('[data-overlay]')].some(
        (item) => item.getAttribute('aria-label') === '批量添加',
      ),
    ).toBe(false)
    await clickText(wrapper, '批量添加')
    await vi.waitFor(() => expect(wrapper.find('textarea[name="batch-text"]').exists()).toBe(true))
    expect((wrapper.get('textarea[name="batch-text"]').element as HTMLTextAreaElement).value).toBe(
      '',
    )
    wrapper.unmount()
  })

  it('hides write actions from a manager', async () => {
    install((url) => {
      if (url.pathname === '/api/auth/me')
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      if (url.pathname === '/api/users') return json({ items: [other], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/org/users')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Bea'))
    expect(wrapper.findAll('button').some((item) => item.text() === '添加用户')).toBe(false)
    expect(wrapper.findAll('button').some((item) => item.text() === '停用')).toBe(false)
    wrapper.unmount()
  })

  it('tells someone who cannot manage who adds the first user', async () => {
    install((url) => {
      if (url.pathname === '/api/auth/me')
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/org/users')
    await vi.waitFor(() => expect(wrapper.text()).toContain('请管理员添加'))
    expect(wrapper.text()).not.toContain('添加一个人')
    expect(wrapper.findAll('button').some((item) => item.text() === '添加用户')).toBe(false)
    wrapper.unmount()
  })

  it('edits one person, refuses the last admin, and changes a project role', async () => {
    const seen = install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'GET' && url.pathname === `/api/users/${other.id}`) {
        return json({ ...other, locked: true, mustChangePassword: true, phone: '1' })
      }
      if (url.pathname === `/api/users/${other.id}/projects`) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-0000000000c1',
              code: 'shop',
              name: '门店',
              role: 'developer',
              status: 'active',
            },
          ],
        })
      }
      if (url.pathname === '/api/projects') {
        return json({
          items: [
            { id: '00000000-0000-0000-0000-000000000010', code: 'shop', name: '门店' },
            { id: '00000000-0000-0000-0000-000000000011', code: 'lab', name: '实验室' },
          ],
        })
      }
      if (method === 'POST' && url.pathname === '/api/projects/lab/members') return json({})
      if (method === 'PATCH' && url.pathname.includes('/members/')) return json({})
      if (method === 'PATCH' && url.pathname === `/api/users/${other.id}`) {
        const body = seen.at(-1)?.body ?? ''
        if (body.includes('"status":"disabled"')) {
          return json({ error: { code: 'LAST_ADMIN', message: 'last' } }, 409)
        }
        return json({ ...other, locked: false, mustChangePassword: true, phone: '1' })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(`/org/users/${other.id}`)
    await vi.waitFor(() => expect(wrapper.text()).toContain('实验室'))
    expect(wrapper.text()).toContain('门店')
    expect(wrapper.text()).toContain('必须修改密码')
    await clickText(wrapper, '编辑用户')
    await vi.waitFor(() => wrapper.get('input[name="edit-name"]'))
    expect(wrapper.get('input[name="edit-name"]').element.closest('form')?.textContent).toContain(
      '部门',
    )
    setField(wrapper, 'edit-name', 'Ada')
    submitNamed(wrapper, 'edit-name')
    await flushPromises()
    expect(seen.some((call) => call.method === 'PATCH' && call.body.includes('"name":"Ada"'))).toBe(
      true,
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('已保存'))

    await clickText(wrapper, '停用')
    await clickText(wrapper, '取消')
    expect(seen.some((call) => call.body.includes('"status":"disabled"'))).toBe(false)
    await clickText(wrapper, '停用')
    const confirm = wrapper.findAll('button').filter((item) => item.text() === '停用')
    await confirm.at(-1)!.trigger('click')
    await flushPromises()
    expect(seen.some((call) => call.body.includes('"status":"disabled"'))).toBe(true)
    await vi.waitFor(() => expect(wrapper.text()).toContain('至少要留一位在岗的系统管理员'))

    await clickText(wrapper, '解锁')
    await flushPromises()
    expect(seen.some((call) => call.body.includes('"unlock":true'))).toBe(true)

    await wrapper.get('select[name="member-shop"]').setValue('tester')
    await clickText(wrapper, '保存角色')
    await flushPromises()
    expect(
      seen.some(
        (call) =>
          call.method === 'PATCH' &&
          call.url.includes('/api/projects/shop/members/') &&
          call.body.includes('"role":"tester"'),
      ),
    ).toBe(true)

    await wrapper.get('select[name="project"]').setValue('lab')
    submitNamed(wrapper, 'project')
    await flushPromises()
    expect(
      seen.some(
        (call) =>
          call.method === 'POST' &&
          call.url.includes('/api/projects/lab/members') &&
          call.body.includes('bea@example.com'),
      ),
    ).toBe(true)
    await clickText(wrapper, '重置密码')
    setField(wrapper, 'reset-password', 'correct-horse-9')
    submitNamed(wrapper, 'reset-password')
    await flushPromises()
    expect(wrapper.text()).toContain('已重置')
    expect(wrapper.text()).toContain('correct-horse-9')
    wrapper.unmount()
  })

  it('shows an add-user failure inside the sheet', async () => {
    install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'POST' && url.pathname === '/api/users') {
        return json({ error: { code: 'ALREADY_EXISTS', message: 'taken' } }, 409)
      }
      if (url.pathname === '/api/users') return json({ items: [ada], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/org/users')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Ada'))
    await clickText(wrapper, '添加用户')
    await vi.waitFor(() => expect(wrapper.find('#add-user').exists()).toBe(true))
    setField(wrapper, 'name', '甲')
    setField(wrapper, 'email', 'jia@example.com')
    setField(wrapper, 'password', 'correct-horse-1')
    submitNamed(wrapper, 'email')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('#add-user [role="alert"]').text()).toBe(
        '登录名或邮箱已经存在，请核对后重试。',
      ),
    )
    expect(wrapper.find('.person-list [role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps a failed disable inside the dialog', async () => {
    install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'PATCH' && url.pathname === `/api/users/${other.id}`) {
        return json({ error: { code: 'LAST_ADMIN', message: 'last' } }, 409)
      }
      if (url.pathname === `/api/users/${other.id}`) return json(other)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(`/org/users/${other.id}`)
    await vi.waitFor(() => expect(wrapper.text()).toContain('Bea'))
    await clickText(wrapper, '停用')
    const confirm = wrapper.findAll('button').filter((item) => item.text() === '停用')
    await confirm.at(-1)!.trigger('click')
    await flushPromises()
    const dialog = overlayPanel(wrapper.element, '停用 Bea？')
    expect(dialog.textContent).toContain('至少要留一位在岗的系统管理员')
    expect(dialog.querySelector('[role="alert"]')).not.toBeNull()
    wrapper.unmount()
  })

  it('tells someone who cannot manage who adds a person to a project', async () => {
    install((url) => {
      if (url.pathname === '/api/auth/me') {
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      }
      if (url.pathname === `/api/users/${other.id}`) return json(other)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(`/org/users/${other.id}`)
    await vi.waitFor(() => expect(wrapper.text()).toContain('请管理员把这个人加进项目'))
    expect(wrapper.text()).not.toContain('加进一个项目后')
    wrapper.unmount()
  })
})
