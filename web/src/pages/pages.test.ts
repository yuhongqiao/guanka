import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ReasonDialog from '@/components/ReasonDialog.vue'
import { i18n } from '@/i18n'
import { confirmButton, json, me, mountApp, stubFetch } from '@/test/mount'

const emptyPage = { items: [], total: 0 }
const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  myRole: 'manager',
}

function pageFor(url: URL, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (mode === 'hang') return new Promise<Response>(() => {})
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects' && !url.pathname.endsWith('/versions')) {
    if (mode === 'error' && url.pathname === '/api/projects') {
      return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    }
    const actions = ['create', 'overview']
    return json(
      mode === 'data'
        ? { items: [project], total: 1, allowedActions: actions }
        : { ...emptyPage, allowedActions: actions },
    )
  }
  if (url.pathname.endsWith('/versions')) {
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    return json(
      mode === 'data'
        ? {
            items: [
              {
                id: '00000000-0000-0000-0000-000000000020',
                code: 'v1.0',
                scope: '第一版',
                status: 'open',
                phases: [],
              },
            ],
            total: 1,
          }
        : emptyPage,
    )
  }
  if (url.pathname === '/api/users') {
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    return json(mode === 'data' ? { items: [{ ...me, name: 'Ada' }], total: 1 } : emptyPage)
  }
  if (url.pathname.endsWith('/reviews') && mode === 'error') {
    return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
  }
  return json(emptyPage)
}

beforeEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('page states', () => {
  it('shows loading, then an empty list, an error, and a project', async () => {
    stubFetch((url) =>
      url.pathname === '/api/projects' ? new Promise<Response>(() => {}) : pageFor(url, 'empty'),
    )
    const loading = await mountApp('/projects')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url) => pageFor(url, 'empty'))
    const empty = await mountApp('/projects')
    await vi.waitFor(() => expect(empty.text()).toContain('你还没有参与任何项目'))
    expect(empty.text()).toContain('新建一个项目，然后把人加进来。')
    empty.unmount()

    stubFetch((url) => pageFor(url, 'error'))
    const failed = await mountApp('/projects')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url) => pageFor(url, 'data'))
    const data = await mountApp('/projects')
    await vi.waitFor(() => expect(data.text()).toContain('门店收银'))
  })

  it('shows the owner and current phase on project cards and tables', async () => {
    const shop = {
      ...project,
      ownerName: '林夏',
      currentPhase: 'prototype',
    }
    const empty = {
      id: '00000000-0000-0000-0000-000000000011',
      code: 'empty',
      name: '空项目',
      myRole: 'developer',
      ownerName: '',
      currentPhase: '',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') {
        return json({ items: [shop, empty], total: 2, allowedActions: ['create', 'overview'] })
      }
      if (url.pathname === '/api/portfolio') {
        return json({
          activeProjects: 1,
          redProjects: 0,
          pendingReviews: 0,
          severeBugs: 0,
          total: 2,
          items: [
            {
              code: 'shop',
              name: '门店收银',
              ownerId: '',
              ownerName: '林夏',
              currentPhase: 'prototype',
              currentVersion: 'v1.0',
              health: 'green',
              healthReasons: [],
              phaseStatus: 'in_progress',
              status: 'active',
              blockers: 0,
              pendingReviews: 0,
              severeBugs: 0,
              overdueTasks: 0,
              requirementPassed: 1,
              requirementTotal: 2,
            },
            {
              code: 'empty',
              name: '空项目',
              ownerId: '',
              ownerName: '',
              currentPhase: '',
              currentVersion: '',
              health: '',
              healthReasons: [],
              phaseStatus: '',
              status: 'active',
              blockers: 0,
              pendingReviews: 0,
              severeBugs: 0,
              overdueTasks: 0,
              requirementPassed: 0,
              requirementTotal: 0,
            },
          ],
        })
      }
      return json(emptyPage)
    })
    const cards = await mountApp('/projects')
    await vi.waitFor(() => expect(cards.text()).toContain('林夏'))
    expect(cards.text()).toContain('负责人')
    expect(cards.text()).toContain('当前阶段')
    expect(cards.text()).toContain('原型')
    const blank = cards.findAll('a').find((item) => item.text().includes('空项目'))
    expect(blank?.text()).toContain('—')

    await cards
      .findAll('button')
      .find((item) => item.text() === '表格')
      ?.trigger('click')
    await flushPromises()
    const tableRow = cards.findAll('tr').find((item) => item.text().includes('门店收银'))
    expect(tableRow?.text()).toContain('林夏')
    expect(tableRow?.text()).toContain('原型')

    await cards
      .findAll('button')
      .find((item) => item.text() === '总览')
      ?.trigger('click')
    await vi.waitFor(() => {
      const overview = cards.findAll('tr').find((item) => item.text().includes('门店收银'))
      expect(overview?.text()).toContain('林夏')
      expect(overview?.text()).toContain('原型')
    })
    cards.unmount()
  })

  it('shows the same three states for users, versions and reviews', async () => {
    const emptyCopy: Record<string, string> = {
      '/org/users': '还没有用户。添加一个人，就能进项目。',
      '/projects/shop/versions': '还没有版本。建一个版本，再往里面排工作。',
      '/projects/shop/reviews': '需求做完一关后在这里申请验收，验收人都通过就过关。',
    }
    for (const path of ['/org/users', '/projects/shop/versions', '/projects/shop/reviews']) {
      stubFetch((url) => pageFor(url, 'empty'))
      const empty = await mountApp(path)
      await vi.waitFor(() => expect(empty.text()).toContain(emptyCopy[path] ?? ''))
      empty.unmount()

      stubFetch((url) => pageFor(url, 'error'))
      const failed = await mountApp(path)
      await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
      failed.unmount()
    }

    stubFetch((url) => pageFor(url, 'data'))
    const versions = await mountApp('/projects/shop/versions')
    await vi.waitFor(() => expect(versions.text()).toContain('v1.0'))
  })
})

describe('review and navigation', () => {
  const review = {
    id: '00000000-0000-0000-0000-000000000030',
    version: 'v1.0',
    phase: 'requirement',
    status: 'pending',
    selfCheck: '自测过了',
    issues: '退款文案',
    deadline: '2026-12-01',
    applicantName: 'Claude',
    applicantKind: 'agent',
    ownerName: 'Ada',
    createdAt: '2026-11-28T00:00:00Z',
    criteria: ['能退货'],
    allowedActions: ['vote', 'withdraw'],
    items: [
      {
        requirement: 'REQ-001',
        name: '收银',
        links: ['javascript:alert(1)', 'https://example.com/doc'],
      },
    ],
    approvers: [
      {
        userId: me.id,
        name: 'Ada',
        conclusion: 'pass',
        comment: '原文还在',
        checks: [{ text: '能退货', result: 'pass' }],
        issues: '先改文案',
        deadline: '2026-12-01',
      },
    ],
  }

  function reviewFetch(url: URL) {
    if (url.pathname === '/api/auth/me') return json(me)
    if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
    if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) return json(review)
    if (url.pathname.endsWith('/reviews')) return json({ items: [], total: 0 })
    return json(emptyPage)
  }

  it('does not default a vote, blocks javascript links, and confirms before sending', async () => {
    stubFetch(reviewFetch)
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('阶段验收'))
    expect(wrapper.text()).toContain('待审')
    expect(wrapper.text()).toContain('退款文案')
    expect(wrapper.text()).toContain('原文还在')
    expect(wrapper.text()).toContain('能退货')
    expect(wrapper.find('input[name="conclusion"]:checked').exists()).toBe(false)
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false)
    expect(wrapper.find('a[href="https://example.com/doc"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="review-release"]').exists()).toBe(false)

    const reviews = wrapper.get('[data-testid="pending-reviews"]')
    expect(reviews.attributes('href')).toContain('mine=1')
    expect(wrapper.text()).toContain('评审')

    await wrapper.get('input[name="criterion-0"][value="pass"]').setValue(true)
    await wrapper.get('input[name="conclusion"][value="reject"]').setValue(true)
    const vote = wrapper
      .findAll('form')
      .find((form) => form.find('input[name="conclusion"]').exists())
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await vote?.trigger('submit')
    await flushPromises()
    expect(document.querySelector('[data-testid="confirm-action"]')).toBeNull()
    await wrapper.get('#vote-comment').setValue('验收标准写不清')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    await vote?.trigger('submit')
    await flushPromises()
    expect(document.body.textContent).toContain('结论是“不通过”，提交后不能修改。')
    expect(confirmButton('confirm-cancel').exists()).toBe(true)
    const fetchMock = vi.mocked(fetch)
    const voted = fetchMock.mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      return url.includes('/votes')
    })
    expect(voted).toBe(false)
  })

  it('shows case counts on a testing review', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) {
        return json({
          ...review,
          phase: 'testing',
          allowedActions: [],
          testing: [
            {
              requirement: 'REQ-001',
              name: '收银',
              caseCount: 3,
              run: 'TR-1',
              passed: 1,
              failed: 1,
              blocked: 0,
              skipped: 1,
              pending: 0,
              executed: 3,
              passRate: 50,
              openBugs: 1,
            },
            {
              requirement: 'REQ-002',
              name: '导出',
              caseCount: 2,
              run: 'TR-2',
              passed: 0,
              failed: 0,
              blocked: 1,
              skipped: 1,
              pending: 1,
              executed: 2,
              passRate: 0,
              openBugs: 0,
            },
          ],
        })
      }
      return reviewFetch(url)
    })
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="review-testing"]').text()).toContain('TR-1'),
    )
    const block = wrapper.get('[data-testid="review-testing"]')
    expect(block.text()).toContain('50% · 跳过 1 · 未执行 0')
    expect(block.text()).toContain('— · 跳过 1 · 未执行 1')
    expect(wrapper.find('[data-testid="review-release"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows a testing gap under the requirement and keeps approved facts beside the live ones', async () => {
    const numbers = {
      requirement: 'REQ-001',
      name: '收银',
      caseCount: 1,
      run: 'TR-1',
      passed: 1,
      failed: 0,
      blocked: 0,
      skipped: 0,
      pending: 0,
      executed: 1,
      passRate: 100,
      openBugs: 0,
    }
    stubFetch((url) => {
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) {
        return json({
          ...review,
          phase: 'testing',
          status: 'passed',
          allowedActions: [],
          items: [{ requirement: 'REQ-001', name: '收银', links: [] }],
          testGaps: [{ requirement: 'REQ-001', kind: 'not_run', count: 2, message: 'ignored' }],
          approvedTesting: [numbers],
          testing: [{ ...numbers, passed: 0, failed: 1, passRate: 0 }],
        })
      }
      return reviewFetch(url)
    })
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="test-gap"]').text()).toContain('有 2 条用例还没执行'),
    )
    const approved = wrapper.get('[data-testid="testing-approved"]')
    expect(wrapper.find('[data-testid="testing-now"]').exists()).toBe(false)
    expect(approved.get('[data-testid="testing-caption"]').text()).toBe(
      '批准时的测试情况，和现在不同的已标出',
    )
    const cells = approved.findAll('tbody td')
    expect(cells[1]?.text().replace(/\s+/g, ' ').trim()).toBe('1')
    expect(cells[3]?.text().replace(/\s+/g, ' ').trim()).toBe('100% 现在 0% · 跳过 0 · 未执行 0')
    expect(cells[4]?.text().replace(/\s+/g, ' ').trim()).toBe('0')
    wrapper.unmount()
  })

  it('lists production releases on a release review', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) {
        return json({
          ...review,
          phase: 'release',
          allowedActions: [],
          productionDeployments: [
            {
              id: '00000000-0000-0000-0000-0000000000d2',
              environmentId: '00000000-0000-0000-0000-0000000000e2',
              environment: '生产环境',
              purpose: 'production',
              version: 'v1.0',
              commit: 'def5678',
              result: 'success',
              deployedAt: '2026-11-26T00:00:00Z',
              actorKind: 'human',
              actorName: '林夏',
              requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
            },
          ],
        })
      }
      return reviewFetch(url)
    })
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="review-release"]').text()).toContain('生产环境'),
    )
    const block = wrapper.get('[data-testid="review-release"]')
    expect(block.text()).toContain('环境')
    expect(block.text()).toContain('谁记的')
    expect(block.text()).toContain('v1.0 def5678')
    expect(block.text()).toContain('林夏')
    expect(block.text()).toContain('成功')
    wrapper.unmount()
  })

  it('shows a withdrawn review', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) {
        return json({ ...review, status: 'withdrawn', allowedActions: [] })
      }
      return reviewFetch(url)
    })
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('已撤回'))
  })
})

describe('ReasonDialog', () => {
  it('labels the field 理由 and shows the error inside the dialog', () => {
    const wrapper = mount(ReasonDialog, {
      props: { open: true, reason: '', title: '跳过阶段', error: '版本已关闭' },
      global: { plugins: [i18n] },
    })
    expect(wrapper.text()).toContain('理由')
    expect(wrapper.text()).toContain('版本已关闭')
  })
})
