import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const info = {
  version: '0.1.0',
  migrationVersion: 13,
  queued: 2,
  running: 1,
  failed: 1,
  recentFailures: [{ id: '1', kind: 'mail', error: 'dial failed', at: '2026-12-01T00:00:00Z' }],
  diskBytes: 2048,
  publicUrl: 'http://localhost:3000',
  prototypeUrl: 'http://localhost:4173',
}

function install(body: unknown, fail = false) {
  stubFetch((url) => {
    if (url.pathname === '/api/auth/me') return json(me)
    if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
    if (url.pathname === '/api/admin/system') {
      if (fail) return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      return json(body)
    }
    return json({ items: [], total: 0 })
  })
}

beforeEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
})

afterEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  vi.unstubAllGlobals()
})

describe('system info', () => {
  it('shows loading, an error, the counters, and an empty failure list', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/admin/system') return new Promise<Response>(() => {})
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/admin/system')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    install(info, true)
    const failed = await mountApp('/admin/system')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    expect(failed.text()).toContain('重试')
    failed.unmount()

    install(info)
    const data = await mountApp('/admin/system')
    await vi.waitFor(() => expect(data.text()).toContain('0.1.0'))
    expect(data.text()).toContain('13')
    expect(data.text()).toContain('dial failed')
    expect(data.text()).toContain('2048')
    expect(data.text()).toContain('http://localhost:3000')
    data.unmount()

    install({ ...info, failed: 0, recentFailures: [], queued: 0, running: 0 })
    const quiet = await mountApp('/admin/system')
    await vi.waitFor(() => expect(quiet.text()).toContain('没有失败的任务'))
    expect(quiet.text()).toContain('0.1.0')
    quiet.unmount()
  })

  it('shows the English labels', async () => {
    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    install({ ...info, failed: 0, recentFailures: [] })
    const wrapper = await mountApp('/admin/system')
    await vi.waitFor(() => expect(wrapper.text()).toContain('No failed jobs'))
    expect(wrapper.text()).toContain('System info')
    expect(wrapper.text()).toContain('Version')
    wrapper.unmount()
  })
})
