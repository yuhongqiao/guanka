import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { me, mountApp } from '@/test/mount'

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  vi.unstubAllGlobals()
})

describe('login page', () => {
  it('opens the password page when the account must change its password', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        const url = new URL(request.url)
        if (url.pathname === '/api/auth/login') return json({ ...me, mustChangePassword: true })
        if (url.pathname === '/api/me') {
          return json({ error: { code: 'PASSWORD_CHANGE_REQUIRED', message: 'change' } }, 403)
        }
        if (url.pathname === '/api/auth/me') return json({ ...me, mustChangePassword: true })
        return json({ items: [], total: 0 })
      }),
    )
    const wrapper = await mountApp('/login')
    await wrapper.get('#email').setValue('ada@example.com')
    await wrapper.get('#password').setValue('correct-horse-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('首次登录或密码被重置，请先修改密码'))
    wrapper.unmount()
  })

  it('shows a bad password above the fields and returns to the requested page', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        const url = new URL(request.url)
        if (url.pathname === '/api/auth/login') {
          return json({ error: { code: 'INVALID_CREDENTIALS', message: 'no' } }, 401)
        }
        if (url.pathname === '/api/auth/options') return json({ allowSignup: false })
        return json({ error: { code: 'UNAUTHENTICATED', message: 'no' } }, 401)
      }),
    )
    const failed = await mountApp('/login')
    await failed.get('#email').setValue('ada@example.com')
    await failed.get('#password').setValue('wrong-password')
    await failed.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(failed.text()).toContain('登录名、邮箱或密码不正确'))
    const html = failed.html()
    expect(html.indexOf('登录名、邮箱或密码不正确')).toBeLessThan(html.indexOf('id="email"'))
    failed.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        const url = new URL(request.url)
        if (url.pathname === '/api/auth/login' || url.pathname === '/api/auth/me') return json(me)
        if (url.pathname === '/api/auth/options') return json({ allowSignup: false })
        if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
        return json({ items: [], total: 0 })
      }),
    )
    const back = await mountApp('/login?redirect=/projects')
    await back.get('#email').setValue('ada@example.com')
    await back.get('#password').setValue('correct-horse-1')
    await back.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(back.text()).toContain('你还没有参与任何项目'))
    back.unmount()
  })

  it('shows the locked-account message', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ error: { code: 'ACCOUNT_LOCKED', message: 'locked' } }, 401)),
    )
    const wrapper = await mountApp('/login')
    await wrapper.get('#email').setValue('ada@example.com')
    await wrapper.get('#password').setValue('wrong-password')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('账号已锁定，请稍后再试或联系管理员'))
    wrapper.unmount()
  })

  it('hides the register link unless the server allows sign-up', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: false })),
    )
    const closed = await mountApp('/login')
    await flushPromises()
    expect(closed.text()).not.toContain('注册账号')
    closed.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        if (new URL(request.url).pathname === '/api/auth/options')
          return json({ allowSignup: true })
        return json({ items: [], total: 0 })
      }),
    )
    const open = await mountApp('/login')
    await vi.waitFor(() => expect(open.text()).toContain('注册账号'))
    expect(open.find('a[href="/api/auth/oidc/start"]').exists()).toBe(false)
    open.unmount()
  })

  it('shows the company sign-in button and the reason a company sign-in failed', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json({ allowSignup: false, oidcEnabled: true, oidcButtonText: '用门店账号登录' }),
      ),
    )
    const named = await mountApp('/login')
    await vi.waitFor(() => expect(named.text()).toContain('用门店账号登录'))
    expect(named.find('a[href="/api/auth/oidc/start"]').exists()).toBe(true)
    named.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: false, oidcEnabled: true, oidcButtonText: '' })),
    )
    const fallback = await mountApp('/login?oidc=OIDC_STATE_INVALID')
    await vi.waitFor(() => expect(fallback.text()).toContain('用公司账号登录'))
    expect(fallback.text()).toContain('登录状态已失效，请重新开始')
    fallback.unmount()
  })

  it('uses the English company sign-in label', async () => {
    localStorage.setItem('guanka.locale', 'en')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: false, oidcEnabled: true, oidcButtonText: '' })),
    )
    const wrapper = await mountApp('/login')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Sign in with your company account'))
    wrapper.unmount()
  })

  it('uses the system name, and the product name when that is empty', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json({
          allowSignup: false,
          oidcEnabled: false,
          oidcButtonText: '',
          systemName: '  南栈  ',
        }),
      ),
    )
    const named = await mountApp('/login')
    await vi.waitFor(() => expect(document.title).toBe('南栈'))
    expect(named.text()).toContain('南栈')
    expect(named.text()).not.toContain('关卡')
    expect(named.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(named.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe('南栈')
    named.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json({ allowSignup: false, oidcEnabled: false, oidcButtonText: '', systemName: '' }),
      ),
    )
    const plain = await mountApp('/login')
    await vi.waitFor(() => expect(plain.text()).toContain('关卡'))
    expect(document.title).toBe('关卡')
    expect(plain.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(plain.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe('关卡')
    plain.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/login')
    await vi.waitFor(() => expect(english.text()).toContain('Guanka'))
    expect(document.title).toBe('Guanka')
    expect(english.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(english.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe(
      'Guanka',
    )
    english.unmount()
  })
})
