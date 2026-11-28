import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { me, mountApp, requestURL } from '@/test/mount'

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('register page', () => {
  it('does not call the server when the two passwords differ', async () => {
    const fetch = vi.fn(async () => json(me))
    vi.stubGlobal('fetch', fetch)
    const wrapper = await mountApp('/register')
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('other-horse-99')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('两次输入的密码不一致')
    expect(fetch).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('says the email is already registered', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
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
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('correct-horse-9')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('已经存在'))
    wrapper.unmount()
  })

  it('creates an ordinary account and opens the project list', async () => {
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : new Request(String(input), init)
        const url = requestURL(request)
        calls.push(`${request.method} ${url.pathname}`)
        if (url.pathname === '/api/auth/register') {
          return json({ ...me, name: '林夏', email: 'lin@example.com', isAdmin: false })
        }
        return json({ items: [], total: 0 })
      }),
    )
    const wrapper = await mountApp('/register')
    await wrapper.get('#name').setValue('林夏')
    await wrapper.get('#email').setValue('lin@example.com')
    await wrapper.get('#password').setValue('correct-horse-9')
    await wrapper.get('#confirm').setValue('correct-horse-9')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(calls).toContain('POST /api/auth/register'))
    wrapper.unmount()
  })
})
