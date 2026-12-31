import { expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

it('shows loading, retry and empty states independently from the bell', async () => {
  let fail: (() => void) | undefined
  let failed = false
  stubFetch((url) => {
    if (url.pathname === '/api/auth/me') return json(me)
    if (
      url.pathname === '/api/notifications' &&
      url.searchParams.get('limit') === '20' &&
      !failed
    ) {
      return new Promise<Response>((resolve) => {
        fail = () => {
          failed = true
          resolve(json({ error: { code: 'UNKNOWN' } }, 500))
        }
      })
    }
    return json({ items: [], unread: 0, more: false })
  })
  const wrapper = await mountApp('/notifications')
  await vi.waitFor(() => expect(wrapper.get('.inbox').text()).toContain('加载中'))
  fail?.()
  await vi.waitFor(() => expect(wrapper.get('.inbox').text()).toContain('消息加载失败'))
  await wrapper.get('.inbox [role="alert"] button').trigger('click')
  await vi.waitFor(() => expect(wrapper.get('.inbox').text()).toContain('暂无消息'))
  wrapper.unmount()
})
