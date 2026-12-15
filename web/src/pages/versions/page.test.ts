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
    await vi.waitFor(() =>
      expect(drawer.textContent).toContain('提交的内容没通过检查，请核对后再提交'),
    )
    expect(drawer.textContent).not.toContain('标出的')
    const outside = [...page.element.querySelectorAll('[role="alert"]')].filter(
      (node) => !drawer.contains(node),
    )
    expect(outside).toHaveLength(0)
    page.unmount()
  })

  it('closes an open version from the card and reopens a closed one', async () => {
    const bodies: { path: string; body: string }[] = []
    const openVersion = {
      id: 'v1',
      code: 'v1.0',
      scope: '首版',
      status: 'open',
      phases: [],
      allowedActions: ['edit', 'close'],
    }
    const closedVersion = {
      ...openVersion,
      id: 'v0',
      code: 'v0.9',
      status: 'closed',
      allowedActions: ['edit', 'reopen'],
    }
    stubFetch((url, init) => {
      if (init?.method === 'PATCH' && url.pathname.includes('/versions/')) {
        bodies.push({ path: url.pathname, body: String(init.body ?? '') })
        return json({ id: 'v', code: 'v1.0', scope: '', status: 'open', phases: [] })
      }
      if (url.pathname.endsWith('/versions')) {
        return json({ items: [openVersion, closedVersion], total: 2 })
      }
      if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
      return shell(url)
    })
    const page = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(page.text()).toContain('v1.0'))
    const openCard = page.findAll('article').find((item) => item.text().includes('v1.0'))
    const closedCard = page.findAll('article').find((item) => item.text().includes('v0.9'))
    expect(openCard?.get('[data-testid="version-close"]').text()).toBe('关闭')
    expect(openCard?.find('[data-testid="version-reopen"]').exists()).toBe(false)
    expect(closedCard?.get('[data-testid="version-reopen"]').text()).toBe('重新打开')
    expect(closedCard?.find('[data-testid="version-close"]').exists()).toBe(false)

    await openCard
      ?.findAll('button')
      .find((item) => item.text() === '编辑版本')
      ?.trigger('click')
    await vi.waitFor(() => page.get('[id="scope-v1.0"]'))
    const drawer = overlayPanel(page.element, '编辑版本')
    const labels = [...drawer.querySelectorAll('button')].map((item) => item.textContent?.trim())
    expect(labels).not.toContain('关闭')
    expect(labels).not.toContain('重新打开')

    await openCard?.get('[data-testid="version-close"]').trigger('click')
    await vi.waitFor(() => page.get('[data-testid="version-close-confirm"]'))
    expect(page.text()).toContain('关闭版本 v1.0？')
    await vi.waitFor(() =>
      expect(
        (page.get('[data-testid="version-close-confirm"]').element as HTMLButtonElement).disabled,
      ).toBe(false),
    )
    await page.get('[data-testid="version-close-confirm"]').trigger('click')
    await flushPromises()
    const closedBody = JSON.parse(bodies.at(-1)?.body ?? '{}') as { status?: string }
    expect(bodies.at(-1)?.path).toContain('/versions/v1.0')
    expect(closedBody.status).toBe('closed')

    await closedCard?.get('[data-testid="version-reopen"]').trigger('click')
    await flushPromises()
    const reopened = JSON.parse(bodies.at(-1)?.body ?? '{}') as { status?: string; scope?: string }
    expect(bodies.at(-1)?.path).toContain('/versions/v0.9')
    expect(reopened).toEqual({ status: 'open' })
    page.unmount()
  })

  it('lists a milestone date change with the phase date changes', async () => {
    const openVersion = {
      id: 'v1',
      code: 'v1',
      scope: '第一版',
      status: 'open',
      phases: [],
      allowedActions: ['edit'],
    }
    stubFetch((url) => {
      if (url.pathname.endsWith('/plan-changes')) {
        return json({
          items: [
            {
              id: 'c1',
              kind: 'milestone',
              phase: '',
              milestoneCode: 'M1',
              milestoneName: '功能冻结',
              oldPlanned: '2026-12-11',
              newPlanned: '2026-12-12',
              reason: '联调顺延',
              changedBy: '林夏',
              createdAt: '2026-12-07T01:00:00Z',
            },
            {
              id: 'c2',
              kind: 'phase',
              phase: 'development',
              oldPlanned: '2026-12-15',
              newPlanned: '2026-12-16',
              reason: '开发顺延',
              changedBy: '周宁',
              createdAt: '2026-12-06T01:00:00Z',
            },
          ],
          total: 2,
        })
      }
      if (url.pathname.endsWith('/versions')) return json({ items: [openVersion], total: 1 })
      if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
      return shell(url)
    })
    const page = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(page.text()).toContain('v1'))
    await page.get('[data-testid="plan-history"]').trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('里程碑 M1 功能冻结：12-11 → 12-12'))
    expect(page.text()).toContain('联调顺延')
    expect(page.text()).toContain('林夏')
    expect(page.text()).toContain('开发')
    expect(page.text()).toContain('2026-12-15')
    expect(page.text()).toContain('2026-12-16')
    expect(page.text()).toContain('开发顺延')
    page.unmount()
  })
})
