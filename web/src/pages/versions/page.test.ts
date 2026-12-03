import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

function shell(url: URL, role = project) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [role], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(role)
  if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('versions page', () => {
  it('opens the create drawer from the address and sends planned dates', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' && url.pathname.endsWith('/versions')) {
        bodies.push(String(init.body ?? ''))
        return json({ id: 'v', code: 'v1.2', scope: '', status: 'open', phases: [] })
      }
      return shell(url)
    })
    const page = await mountApp('/projects/shop/versions?create=1')
    await vi.waitFor(() => page.get('#version-code'))
    expect(page.get('[data-testid="shell-path"]').text()).not.toContain('create=1')
    await page.get('#version-code').setValue('v1.2')
    const dates = page.findAll('input[type="date"]')
    expect(dates.length).toBe(6)
    await dates[0]?.setValue('2026-12-20')
    page
      .get('#version-code')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const sent = JSON.parse(bodies[0] ?? '{}') as { code?: string; dates?: Record<string, string> }
    expect(sent.code).toBe('v1.2')
    expect(sent.dates?.requirement).toBe('2026-12-20')
    expect(sent.dates?.release).toBe('')
    page.unmount()

    stubFetch((url) => shell(url, { ...project, myRole: 'developer' }))
    const other = await mountApp('/projects/shop/versions?create=1')
    await vi.waitFor(() => expect(other.text()).toContain('版本'))
    await flushPromises()
    expect(other.find('#version-code').exists()).toBe(false)
    expect(other.get('[data-testid="shell-path"]').text()).not.toContain('create=1')
    other.unmount()
  })

  it('shows a create failure inside the drawer', async () => {
    stubFetch((url, init) => {
      if (init?.method === 'POST' && url.pathname.endsWith('/versions')) {
        return json({ error: { code: 'VALIDATION_FAILED', message: 'bad code' } }, 422)
      }
      return shell(url)
    })
    const page = await mountApp('/projects/shop/versions?create=1')
    await vi.waitFor(() => page.get('#version-code'))
    await page.get('#version-code').setValue('v1.2')
    page
      .get('#version-code')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const drawer = overlayPanel(page.element, '建版本')
    await vi.waitFor(() => expect(drawer.textContent).toContain('请检查标出的内容'))
    const outside = [...page.element.querySelectorAll('[role="alert"]')].filter(
      (node) => !drawer.contains(node),
    )
    expect(outside).toHaveLength(0)
    page.unmount()
  })
})
