import { afterEach, describe, expect, it, vi } from 'vitest'
import EmptyState from '@/components/EmptyState.vue'
import { json, me, mountApp, stubFetch } from '@/test/mount'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('not-found page', () => {
  it('shows the missing-page message for an unknown route', async () => {
    stubFetch((url) => (url.pathname === '/api/auth/me' ? json(me) : json({ items: [], total: 0 })))
    const wrapper = await mountApp('/no-such-page')
    await vi.waitFor(() => expect(wrapper.text()).toContain('页面不存在'))
    const card = wrapper.findComponent(EmptyState)
    expect(card.exists()).toBe(true)
    expect(card.classes()).toContain('empty-next')
    expect(card.get('p').classes()).toContain('font-medium')
    expect(card.get('p').text()).toBe('页面不存在')
    const back = card.get('a.go-person')
    expect(back.attributes('href')).toBe('/my')
    expect(back.text()).toBe('回到工作台')
    wrapper.unmount()
  })
})
