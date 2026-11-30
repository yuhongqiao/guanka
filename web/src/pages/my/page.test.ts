import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

describe('workbench', () => {
  it('uses the workbench frame and keeps the empty state', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('工作台'))
    expect(wrapper.text()).toContain('手上没有待办')
    wrapper.unmount()
  })
})
