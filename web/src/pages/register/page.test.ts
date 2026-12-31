import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { me, mountApp, requestURL } from '@/test/mount'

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

function allow(extra?: (url: URL, init?: RequestInit) => Response | Promise<Response>) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const url = requestURL(request)
    if (url.pathname === '/api/auth/options') return json({ allowSignup: true })
    return extra ? extra(url, init) : json(me)
  })
}

describe('register page', () => {
  it('says the password needs at least 8 characters', async () => {
    vi.stubGlobal('fetch', allow())
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => wrapper.get('#password'))
    const hints = wrapper.findAll('p.text-muted').map((node) => node.text())
    expect(hints).toContain('至少 8 个字符')
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/register')
    await vi.waitFor(() => english.get('#password'))
    const englishHints = english.findAll('p.text-muted').map((node) => node.text())
    expect(englishHints).toContain('At least 8 characters')
    english.unmount()
  })

  it('shows the server sentence when the password is shorter than 8 characters', async () => {
    const refused = () =>
      json(
        {
          error: {
            code: 'VALIDATION_FAILED',
            message: 'validation failed',
            details: [{ message: 'use at least 8 characters', location: 'body.password' }],
          },
        },
        422,
      )
    vi.stubGlobal('fetch', allow(refused))
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => wrapper.get('#name'))
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('1234567')
    await wrapper.get('#confirm').setValue('1234567')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('密码至少 8 位'))
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/register')
    await vi.waitFor(() => english.get('#name'))
    await english.get('#name').setValue('林夏')
    await english.get('#email').setValue('lin@example.com')
    await english.get('#password').setValue('1234567')
    await english.get('#confirm').setValue('1234567')
    await english.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(english.text()).toContain('Use at least 8 characters'))
    english.unmount()
  })

  it('requires an email when the organization restricts signup domains', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: true, signupEmailRequired: true })),
    )
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => expect(wrapper.get('#email').attributes('required')).toBeDefined())
    expect(wrapper.text()).toContain('本组织限制注册域名')
    wrapper.unmount()
  })

  it('hides the form when sign-up is closed', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: false })),
    )
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => expect(wrapper.text()).toContain('注册已关闭'))
    expect(wrapper.find('#name').exists()).toBe(false)
    expect(wrapper.find('a[href="/login"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('does not call the server when the two passwords differ', async () => {
    const fetch = allow()
    vi.stubGlobal('fetch', fetch)
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => wrapper.get('#name'))
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('other-horse-99')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('两次输入的密码不一致')
    const posted = fetch.mock.calls.some((call) => {
      const input = call[0]
      const url = input instanceof Request ? input.url : String(input)
      return url.includes('/api/auth/register')
    })
    expect(posted).toBe(false)
    wrapper.unmount()
  })

  it('says the email is already registered', async () => {
    vi.stubGlobal(
      'fetch',
      allow(() =>
        json(
          {
            error: {
              code: 'ALREADY_EXISTS',
              message: 'already exists',
              details: [{ message: 'already exists', location: 'body.email' }],
            },
          },
          409,
        ),
      ),
    )
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => wrapper.get('#name'))
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('correct-horse-9')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('已经存在'))
    wrapper.unmount()
  })

  it('registers a username without email and signs in immediately', async () => {
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        const url = requestURL(request)
        calls.push(`${request.method} ${url.pathname}`)
        if (url.pathname === '/api/auth/options') return json({ allowSignup: true })
        if (url.pathname === '/api/auth/register') {
          expect(await request.json()).toMatchObject({ username: 'lin.xia', email: '' })
          return json({ ...me, name: '林夏', username: 'lin.xia', email: '', isAdmin: false })
        }
        return json({ items: [], total: 0 })
      }),
    )
    const wrapper = await mountApp('/register')
    await vi.waitFor(() => wrapper.get('#name'))
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#username').setValue('lin.xia')
    expect(wrapper.get('#email').attributes('required')).toBeUndefined()
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('correct-horse-9')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(calls).toContain('POST /api/auth/register'))
    await vi.waitFor(() => expect(wrapper.find('#password').exists()).toBe(false))
    wrapper.unmount()
  })

  it('uses the system name on the form, and the product name when that is empty', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: true, systemName: '南栈' })),
    )
    const named = await mountApp('/register')
    await vi.waitFor(() => expect(named.text()).toContain('南栈'))
    expect(named.text()).not.toContain('关卡')
    expect(document.title).toBe('南栈')
    expect(named.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(named.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe('南栈')
    named.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({ allowSignup: true, systemName: '' })),
    )
    const plain = await mountApp('/register')
    await vi.waitFor(() => expect(plain.get('form').text()).toContain('关卡'))
    expect(document.title).toBe('关卡')
    expect(plain.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(plain.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe('关卡')
    plain.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/register')
    await vi.waitFor(() => expect(english.get('form').text()).toContain('Guanka'))
    expect(document.title).toBe('Guanka')
    expect(english.get('form svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(english.get('form svg.brand-mark').element.parentElement?.textContent?.trim()).toBe(
      'Guanka',
    )
    english.unmount()
  })
})
