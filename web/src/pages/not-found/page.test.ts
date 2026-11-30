import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('not-found page', () => {
  it('shows the missing-page message for an unknown route', async () => {
    stubFetch((url) => (url.pathname === '/api/auth/me' ? json(me) : json({ items: [], total: 0 })))
    const wrapper = await mountApp('/no-such-page')
    await vi.waitFor(() => expect(wrapper.get('h1').text()).toBe('页面不存在'))
    expect(wrapper.get('a[href="/"]').text()).toContain('回首页')
    wrapper.unmount()
  })
})
