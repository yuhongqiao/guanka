import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { me, mountApp } from '@/test/mount'

const profile = {
  ...me,
  phone: '13800000000',
  jobTitle: '工程师',
  departmentName: '研发',
  emailNotify: true,
  mustChangePassword: false,
  globalRole: 'admin',
  locked: false,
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
})

describe('profile page', () => {
  it('shows loading, an error, and the saved profile', async () => {
    install((url) => {
      if (url.pathname === '/api/me') return new Promise<Response>(() => {})
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/profile')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    install((url) => {
      if (url.pathname === '/api/me')
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/profile')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    const seen = install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'PATCH')
        return json({ ...profile, name: 'Ada Lovelace', phone: '13900000000' })
      if (url.pathname === '/api/me') return json(profile)
      return json({ items: [], total: 0 })
    })
    const data = await mountApp('/profile')
    await vi.waitFor(() =>
      expect(data.get('input[name="name"]').element).toHaveProperty('value', 'Ada'),
    )
    expect(data.get('label[for="profile-name"]').attributes('for')).toBe('profile-name')
    expect(data.get('#profile-name').attributes('id')).toBe('profile-name')
    expect(data.get('input[name="email"]').attributes('disabled')).toBeDefined()
    expect(data.get('input[name="department"]').element).toHaveProperty('value', '研发')
    await data.get('input[name="name"]').setValue('Ada Lovelace')
    await data.get('input[name="phone"]').setValue('13900000000')
    const form = data.get('input[name="name"]').element.closest('form')
    form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(seen.some((call) => call.method === 'PATCH' && call.body.includes('Ada Lovelace'))).toBe(
      true,
    )
    await vi.waitFor(() => expect(data.text()).toContain('已保存'))
    data.unmount()
  })

  it('rejects a mismatched password and changes it when the two entries match', async () => {
    const seen = install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'POST') return new Response(null, { status: 204 })
      if (url.pathname === '/api/me') return json(profile)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/profile')
    await vi.waitFor(() => expect(wrapper.text()).toContain('修改密码'))
    expect(wrapper.get('label[for="old-password"]').text()).toBe('当前密码')
    expect(wrapper.get('label[for="old-password"]').attributes('for')).toBe('old-password')
    expect(wrapper.get('#old-password').attributes('autocomplete')).toBe('current-password')
    expect(wrapper.get('#new-password').attributes('autocomplete')).toBe('new-password')
    expect(wrapper.get('#confirm-password').attributes('autocomplete')).toBe('new-password')
    await wrapper.get('input[name="old-password"]').setValue('correct-horse-1')
    await wrapper.get('input[name="new-password"]').setValue('correct-horse-2')
    await wrapper.get('input[name="confirm-password"]').setValue('correct-horse-3')
    wrapper
      .get('input[name="old-password"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.get('#password').text()).toContain('两次输入的新密码不一致')
    expect(wrapper.get('#profile').text()).not.toContain('两次输入的新密码不一致')
    expect(seen.some((call) => call.url.includes('/api/me/password'))).toBe(false)

    await wrapper.get('input[name="confirm-password"]').setValue('correct-horse-2')
    wrapper
      .get('input[name="old-password"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(
      seen.some((call) => call.method === 'POST' && call.body.includes('correct-horse-2')),
    ).toBe(true)
    await vi.waitFor(() => expect(wrapper.text()).toContain('密码已修改'))
    wrapper.unmount()
  })

  it('shows only the password card when a change is required', async () => {
    install((url) => {
      if (url.pathname === '/api/me') {
        return json({ error: { code: 'PASSWORD_CHANGE_REQUIRED', message: 'change' } }, 403)
      }
      if (url.pathname === '/api/auth/me') return json({ ...me, mustChangePassword: true })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/profile#password')
    await vi.waitFor(() => expect(wrapper.text()).toContain('首次登录或密码被重置，请先修改密码'))
    expect(wrapper.text()).not.toContain('接收邮件通知')
    expect(wrapper.find('input[name="old-password"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('marks the current password when the server says it is wrong', async () => {
    install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'POST') {
        return json(
          {
            error: {
              code: 'VALIDATION_FAILED',
              message: 'check the fields',
              details: [{ location: 'body.oldPassword', message: 'the current password is wrong' }],
            },
          },
          422,
        )
      }
      if (url.pathname === '/api/me') return json(profile)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/profile')
    await vi.waitFor(() => expect(wrapper.text()).toContain('修改密码'))
    await wrapper.get('input[name="old-password"]').setValue('wrong-password-1')
    await wrapper.get('input[name="new-password"]').setValue('correct-horse-2')
    await wrapper.get('input[name="confirm-password"]').setValue('correct-horse-2')
    wrapper
      .get('input[name="old-password"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const input = wrapper.get('#old-password')
    expect(input.attributes('aria-invalid')).toBe('true')
    const described = input.attributes('aria-describedby')
    expect(described).toBeTruthy()
    expect(wrapper.get(`#${described}`).text()).toBe('当前密码不对')
    expect(wrapper.get('#new-password').attributes('aria-invalid')).toBeUndefined()
    wrapper.unmount()
  })

  it('keeps a profile save error on the profile form', async () => {
    install((url, method) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (method === 'PATCH' && url.pathname === '/api/me') {
        return json({ error: { code: 'INTERNAL', message: 'down' } }, 500)
      }
      if (url.pathname === '/api/me') return json(profile)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/profile')
    await vi.waitFor(() =>
      expect(wrapper.get('input[name="name"]').element).toHaveProperty('value', 'Ada'),
    )
    wrapper
      .get('#profile')
      .element.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('#profile [role="alert"]').text()).toBe('服务暂时不可用'),
    )
    expect(wrapper.get('#password').text()).not.toContain('服务暂时不可用')
    wrapper.unmount()
  })
})
