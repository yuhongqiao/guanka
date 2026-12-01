import { DOMWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearToasts, toasts } from '@/lib/toast'
import { confirmButton, json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  myRole: 'manager',
}

const review = {
  id: '00000000-0000-0000-0000-000000000030',
  version: 'v1.0',
  phase: 'design',
  status: 'pending',
  selfCheck: '已自查',
  issues: '',
  deadline: '',
  applicantName: 'Ada',
  applicantKind: 'human',
  ownerName: '',
  createdAt: '2026-11-20T00:00:00Z',
  criteria: [],
  allowedActions: [],
  items: [
    {
      requirement: 'REQ-003',
      name: '退货',
      links: [],
      masterDocHint: { kind: 'design', state: 'missing', from: 1, to: 0 },
    },
  ],
  approvers: [],
  approvedDocs: [],
}

function shell(url: URL) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  return json({ items: [], total: 0 })
}

afterEach(() => {
  clearToasts()
  vi.unstubAllGlobals()
})

describe('review master documents', () => {
  it('warns when the affected document was not updated, then links the new version', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(review)
        : shell(url),
    )
    const missing = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(missing.get('[data-testid="master-doc-hint"]').text()).toContain('开发方案'),
    )
    const hint = missing.get('[data-testid="master-doc-hint"]')
    expect(hint.classes()).toContain('text-danger')
    expect(hint.text()).toContain('还没有提交新版本')
    expect(missing.find('[data-testid="approved-docs"]').exists()).toBe(false)
    missing.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({
            ...review,
            status: 'passed',
            items: [
              {
                requirement: 'REQ-003',
                name: '退货',
                links: [],
                masterDocHint: { kind: 'design', state: 'updated', from: 1, to: 2 },
              },
            ],
            approvedDocs: [
              { kind: 'requirements', version: 1 },
              { kind: 'prototype', version: 1 },
              { kind: 'design', version: 2 },
              { kind: 'test_plan', version: 0 },
            ],
          })
        : shell(url),
    )
    const updated = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(updated.get('[data-testid="master-doc-hint"]').text()).toContain('v1→v2'),
    )
    const row = updated.get('[data-testid="master-doc-hint"]')
    expect(row.classes()).toContain('text-success')
    expect(row.get('a').attributes('href')).toContain('kind=design')
    expect(row.get('a').attributes('href')).toContain('leftVersion=1')
    expect(row.get('a').attributes('href')).toContain('rightVersion=2')
    const approved = updated.get('[data-testid="approved-docs"]')
    expect(approved.text()).toContain('开发方案')
    expect(approved.text()).toContain('v2')
    expect(approved.get('a[href*="kind=design"]').attributes('href')).toContain('version=2')
    expect(approved.text()).toContain('测试方案 —')
    updated.unmount()
  })
})

describe('review vote stamp', () => {
  const gate = {
    ...review,
    phase: 'requirement',
    allowedActions: ['vote'],
    criteria: [] as string[],
    items: [
      {
        requirement: 'REQ-001',
        name: '退货',
        links: [],
        masterDocHint: review.items[0]?.masterDocHint,
      },
    ],
  }

  function page(status: string) {
    stubFetch((url, init) => {
      if (init?.method === 'POST' && url.pathname.endsWith('/votes')) {
        return json({ ...gate, status })
      }
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) return json(gate)
      return shell(url)
    })
  }

  async function vote() {
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('提交'))
    const choice = wrapper.get('input[name="conclusion"][value="pass"]')
    await choice.setValue(true)
    const form = choice.element.closest('form')
    expect(form).toBeInstanceOf(HTMLFormElement)
    await new DOMWrapper(form as HTMLFormElement).trigger('submit')
    await vi.waitFor(() =>
      expect(document.querySelector('[data-testid="confirm-action"]')).not.toBeNull(),
    )
    await confirmButton('confirm-action').trigger('click')
    return wrapper
  }

  it('stamps the toast when the vote passes the gate', async () => {
    page('passed')
    const wrapper = await vote()
    await vi.waitFor(() => expect(toasts.value.some((item) => item.stamp)).toBe(true))
    expect(toasts.value.find((item) => item.stamp)?.text).toBe('已通过：REQ-001 需求关')
    expect(wrapper.find('[data-stamp="pass"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('does not stamp a vote that leaves the review open', async () => {
    page('pending')
    const wrapper = await vote()
    await vi.waitFor(() => expect(toasts.value.some((item) => item.text === '已投票')).toBe(true))
    expect(toasts.value.some((item) => item.stamp)).toBe(false)
    wrapper.unmount()
  })
})
