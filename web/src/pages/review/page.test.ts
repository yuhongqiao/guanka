import { DOMWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { showDateTime } from '@/lib/date'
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
  localStorage.removeItem('guanka.locale')
  i18n.global.locale.value = 'zh-CN'
})

const snapshotFiles = [
  {
    path: '1_需求/REQ-003-退货.md',
    kind: 'doc',
    title: '退货说明',
    commit: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    status: 'unchanged',
  },
  {
    path: '1_需求/REQ-003-说明.md',
    kind: 'doc',
    title: '说明',
    commit: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    status: 'changed',
    currentCommit: 'cccccccccccccccccccccccccccccccccccccccc',
  },
  {
    path: '3_方案/旧方案.md',
    kind: 'doc',
    title: '',
    commit: 'dddddddddddddddddddddddddddddddddddddddd',
    status: 'deleted',
  },
  {
    path: '1_需求/REQ-003-新.md',
    kind: 'doc',
    title: '新的',
    status: 'added',
  },
]

const syncedAt = '2026-12-04T01:02:00Z'
const syncFailedAt = '2026-12-04T03:04:00Z'

function fileItems(failed = false) {
  const stamp = failed ? { syncedAt, syncFailedAt } : { syncedAt }
  return [
    {
      ...review.items[0],
      links: ['https://example.com/return'],
      files: snapshotFiles,
      ...stamp,
    },
    {
      requirement: 'REQ-004',
      name: '对账',
      links: [] as string[],
      files: [snapshotFiles[0]],
      ...stamp,
    },
  ]
}

describe('review repository files', () => {
  it('marks files that changed, disappeared, or appeared, and still offers a vote', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({
            ...review,
            criteria: ['能退货'],
            allowedActions: ['vote'],
            items: fileItems(),
          })
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="review-files"]').text()).toContain('退货说明'),
    )
    const lists = wrapper.findAll('[data-testid="review-files"]')
    expect(lists).toHaveLength(2)
    const rows = lists[0]?.findAll('li') ?? []
    expect(rows).toHaveLength(4)
    const same = rows[0]
    const changed = rows[1]
    const deleted = rows[2]
    const added = rows[3]
    if (!same || !changed || !deleted || !added) throw new Error('missing file row')
    expect(same.classes()).toContain('flex')
    expect(same.classes()).toContain('flex-wrap')
    expect(same.text()).toContain('退货说明')
    expect(same.get('.commit-ref').text()).toBe('aaaaaaa')
    expect(same.get('.commit-ref').attributes('title')).toBe(
      'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    )
    expect(same.text()).not.toContain('申请后又改过')
    expect(same.text()).not.toContain('已删除')
    expect(same.text()).not.toContain('申请后新增')
    expect(same.get('a').attributes('href')).toContain('/projects/shop/repo-docs/')
    expect(changed.get('a').attributes('href')).toContain('/projects/shop/repo-docs/')
    expect(changed.get('.commit-ref').text()).toBe('bbbbbbb')
    expect(changed.get('.commit-ref').attributes('title')).toBe(
      'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    )
    const changedMark = changed.get('[data-testid="review-file-changed"]')
    expect(changedMark.text()).toBe('申请后又改过')
    expect(changedMark.classes()).toContain('status')
    expect(changedMark.attributes('data-status')).toBe('pending_review')
    expect(changedMark.attributes('title')).toBe('现在是 ccccccc')
    expect(deleted.find('a').exists()).toBe(false)
    expect(deleted.get('.line-through').text()).toBe('3_方案/旧方案.md')
    expect(deleted.get('.line-through').classes()).toContain('text-muted')
    expect(deleted.get('.commit-ref').text()).toBe('ddddddd')
    expect(deleted.get('.commit-ref').attributes('title')).toBe(
      'dddddddddddddddddddddddddddddddddddddddd',
    )
    const deletedMark = deleted.get('[data-testid="review-file-deleted"]')
    expect(deletedMark.text()).toBe('已删除')
    expect(deletedMark.classes()).toContain('status')
    expect(deletedMark.attributes('data-status')).toBe('blocked')
    expect(added.get('a').attributes('href')).toContain('/projects/shop/repo-docs/')
    const addedMark = added.get('[data-testid="review-file-added"]')
    expect(addedMark.text()).toBe('申请后新增')
    expect(addedMark.classes()).toContain('status')
    expect(addedMark.attributes('data-status')).toBeUndefined()
    expect(wrapper.findAll('[data-testid="review-file-sync"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="review-file-sync"]').text()).toBe(
      `按最近一次同步比较（${showDateTime(syncedAt)}）`,
    )
    expect(wrapper.find('[data-testid="review-file-sync-failed"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mark-all-pass"]').exists()).toBe(true)
    wrapper.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({ ...review, items: fileItems(true) })
        : shell(url),
    )
    const failed = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(failed.get('[data-testid="review-file-sync-failed"]').text()).toContain(
        '最近一次同步失败',
      ),
    )
    expect(failed.findAll('[data-testid="review-file-sync"]')).toHaveLength(1)
    const note = failed.get('[data-testid="review-file-sync-failed"]')
    expect(note.classes()).toContain('text-warning')
    expect(note.text()).toBe(
      `最近一次同步失败（${showDateTime(syncFailedAt)}），文件状态停在 ${showDateTime(syncedAt)} 那次同步`,
    )
    failed.unmount()
  })

  it('uses the English labels', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({ ...review, items: fileItems(true) })
        : shell(url),
    )
    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('Changed after the request'))
      expect(wrapper.text()).toContain('Deleted')
      expect(wrapper.text()).toContain('Added after the request')
      expect(wrapper.findAll('[data-testid="review-file-sync"]')).toHaveLength(1)
      expect(wrapper.get('[data-testid="review-file-sync"]').text()).toBe(
        `Compared with the latest sync (${showDateTime(syncedAt)})`,
      )
      expect(wrapper.get('[data-testid="review-file-changed"]').attributes('title')).toBe(
        'Now ccccccc',
      )
      const note = wrapper.get('[data-testid="review-file-sync-failed"]')
      expect(note.classes()).toContain('text-warning')
      expect(note.text()).toBe(
        `The latest sync failed (${showDateTime(syncFailedAt)}). File status is from the sync at ${showDateTime(syncedAt)}.`,
      )
    } finally {
      wrapper.unmount()
      localStorage.removeItem('guanka.locale')
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('hides the file list when no snapshot was stored', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(review)
        : shell(url),
    )
    const missing = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(missing.text()).toContain('退货'))
    expect(missing.find('[data-testid="review-files"]').exists()).toBe(false)
    expect(missing.find('[data-testid="review-file-sync"]').exists()).toBe(false)
    missing.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({ ...review, items: [{ ...review.items[0], files: [] }] })
        : shell(url),
    )
    const empty = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(empty.text()).toContain('退货'))
    expect(empty.find('[data-testid="review-files"]').exists()).toBe(false)
    empty.unmount()
  })
})

describe('review status', () => {
  it('calls a rejected review 不通过', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({ ...review, status: 'rejected' })
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('不通过'))
    expect(wrapper.text()).not.toContain('未通过')
    wrapper.unmount()
  })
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

  it('shows the current documents, the neighbors, and a missing acceptance standard', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({
            ...review,
            phase: 'requirement',
            currentDocs: [
              { kind: 'requirements', version: 2 },
              { kind: 'prototype', version: 0 },
              { kind: 'design', version: 0 },
              { kind: 'test_plan', version: 0 },
            ],
            previous: {
              id: '00000000-0000-0000-0000-000000000031',
              status: 'rejected',
              createdAt: '2026-12-03T12:00:00Z',
            },
            next: {
              id: '00000000-0000-0000-0000-000000000032',
              status: 'pending',
              createdAt: '2026-12-05T12:00:00Z',
            },
            items: [{ requirement: 'REQ-003', name: '退货', links: [], noAcceptance: true }],
          })
        : shell(url),
    )
    const page = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(page.get('[data-testid="current-docs"]').text()).toContain('当前主文档'),
    )
    const docs = page.get('[data-testid="current-docs"]')
    expect(docs.get('a').attributes('href')).toContain('kind=requirements')
    expect(docs.get('a').attributes('href')).toContain('version=2')
    expect(docs.text()).toContain('原型 —')
    expect(page.get('[data-testid="review-previous"]').text()).toContain('上一次：不通过（12-03）')
    expect(page.get('[data-testid="review-previous"]').attributes('href')).toContain(
      '00000000-0000-0000-0000-000000000031',
    )
    expect(page.get('[data-testid="review-next"]').text()).toContain('下一次：待审（12-05）')
    expect(page.get('[data-testid="no-acceptance"]').text()).toContain('没有验收标准')
    expect(page.find('[data-testid="approved-docs"]').exists()).toBe(false)
    page.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({
            ...review,
            phase: 'design',
            status: 'passed',
            items: [{ requirement: 'REQ-003', name: '退货', links: [] }],
            currentDocs: [],
          })
        : shell(url),
    )
    const later = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(later.text()).toContain('退货'))
    expect(later.find('[data-testid="current-docs"]').exists()).toBe(false)
    expect(later.find('[data-testid="no-acceptance"]').exists()).toBe(false)
    later.unmount()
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
    expect(document.body.textContent).toContain('提交对 REQ-001 需求关的验收意见？')
    expect(document.body.textContent).toContain('结论是“通过”，提交后不能修改。')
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

  it('counts a passed gate when more than three requirements are covered', async () => {
    const many = {
      ...gate,
      items: ['REQ-001', 'REQ-002', 'REQ-003', 'REQ-004'].map((code) => ({
        requirement: code,
        name: code,
        links: [] as string[],
      })),
    }
    stubFetch((url, init) => {
      if (init?.method === 'POST' && url.pathname.endsWith('/votes')) {
        return json({ ...many, status: 'passed' })
      }
      if (url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')) return json(many)
      return shell(url)
    })
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('提交验收意见'))
    const choice = wrapper.get('input[name="conclusion"][value="pass"]')
    await choice.setValue(true)
    const form = choice.element.closest('form')
    await new DOMWrapper(form as HTMLFormElement).trigger('submit')
    await vi.waitFor(() =>
      expect(document.querySelector('[data-testid="confirm-action"]')).not.toBeNull(),
    )
    expect(document.body.textContent).toContain('提交对 4 条需求需求关的验收意见？')
    expect(document.body.textContent).not.toContain('REQ-001、REQ-002、REQ-003、REQ-004')
    await confirmButton('confirm-action').trigger('click')
    await vi.waitFor(() => expect(toasts.value.some((item) => item.stamp)).toBe(true))
    expect(toasts.value.find((item) => item.stamp)?.text).toBe('已通过：4 条需求的需求关')
    wrapper.unmount()
  })

  it('lists up to three requirement codes in the vote confirm title', async () => {
    const three = {
      ...gate,
      items: ['REQ-001', 'REQ-002', 'REQ-003'].map((code) => ({
        requirement: code,
        name: code,
        links: [] as string[],
      })),
    }
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(three)
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('提交验收意见'))
    const choice = wrapper.get('input[name="conclusion"][value="pass"]')
    await choice.setValue(true)
    const form = choice.element.closest('form')
    await new DOMWrapper(form as HTMLFormElement).trigger('submit')
    await vi.waitFor(() =>
      expect(document.querySelector('[data-testid="confirm-action"]')).not.toBeNull(),
    )
    expect(document.body.textContent).toContain(
      '提交对 REQ-001、REQ-002、REQ-003 需求关的验收意见？',
    )
    wrapper.unmount()
  })
})

describe('review ballot', () => {
  const ballot = {
    ...review,
    phase: 'testing',
    allowedActions: ['vote'],
    criteria: ['能结账', '能退货'],
    items: [
      {
        requirement: 'REQ-001',
        name: '退货',
        links: [] as string[],
        resolvedBugs: ['BUG-11'],
      },
    ],
    approvers: [
      {
        userId: '00000000-0000-0000-0000-0000000000a1',
        name: 'Ada',
        conclusion: 'pass',
        checks: [
          { text: '能结账', result: 'pass' },
          { text: '能退货', result: 'fail' },
        ],
      },
    ],
  }

  it('folds passed checks, keeps a failed one, and reminds about resolved bugs', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(ballot)
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="check-summary"]').text()).toContain('1 条通过、1 条不通过'),
    )
    expect(wrapper.text()).toContain('能退货')
    expect(wrapper.text()).not.toContain('能结账 ·')
    await wrapper.get('[data-testid="check-summary"]').trigger('click')
    expect(wrapper.text()).toContain('能结账')
    expect(wrapper.get('[data-testid="resolved-bugs"]').text()).toContain(
      'REQ-001 有 1 个已解决未关闭的缺陷（BUG-11），上线前请关闭',
    )
    expect(wrapper.get('[data-testid="mark-all-pass"]').text()).toContain('全部标为通过')
    await wrapper.get('[data-testid="mark-all-pass"]').trigger('click')
    expect(wrapper.find('input[name="conclusion"]:checked').exists()).toBe(false)
    expect(
      (wrapper.get('input[name="criterion-0"][value="pass"]').element as HTMLInputElement).checked,
    ).toBe(true)
    expect(
      (wrapper.get('input[name="criterion-1"][value="pass"]').element as HTMLInputElement).checked,
    ).toBe(true)
    expect(wrapper.get('button[type="submit"]').text()).toContain('提交验收意见')
    const legends = wrapper.findAll('legend').map((item) => item.text())
    expect(legends).toContain('能结账')
    expect(legends).toContain('能退货')
    expect(legends).toContain('结论')
    wrapper.unmount()
  })

  it('enables the vote after each criterion and the verdict are pass', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(ballot)
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() => expect(wrapper.text()).toContain('提交验收意见'))
    await wrapper.get('input[name="criterion-0"][value="pass"]').setValue(true)
    await wrapper.get('input[name="criterion-1"][value="pass"]').setValue(true)
    await wrapper.get('input[name="conclusion"][value="pass"]').setValue(true)
    expect(
      (wrapper.get('input[name="criterion-0"][value="pass"]').element as HTMLInputElement).checked,
    ).toBe(true)
    expect((wrapper.get('button[type="submit"]').element as HTMLButtonElement).disabled).toBe(false)
    await wrapper.get('input[name="conclusion"][value="reject"]').setValue(true)
    const mark = wrapper.get('label[for="vote-comment"] .field-required')
    expect(mark.text()).toBe('必填')
    expect(mark.classes()).toContain('field-required')
    wrapper.unmount()
  })

  it('lists this phase’s tasks, an AI assignee, and a dash when evidence is empty', async () => {
    const withTasks = {
      ...review,
      items: [
        {
          requirement: 'REQ-003',
          name: '退货',
          links: [],
          tasks: [
            {
              ref: 'REQ-003/T2',
              name: '写接口',
              assigneeKind: 'agent',
              assigneeName: '助手',
              assigneeOwner: 'Ada',
              status: 'cancelled',
              doneWhen: '接口返回退货单',
              evidence: '',
            },
            {
              ref: 'REQ-003/T1',
              name: '画页面',
              assigneeKind: 'human',
              assigneeName: '林夏',
              status: 'pending_review',
              doneWhen: '',
              evidence: '页面已提交',
            },
          ],
        },
        { requirement: 'REQ-004', name: '对账', links: [], tasks: [] },
      ],
    }
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(withTasks)
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="review-tasks"]').text()).toContain('写接口'),
    )
    const tasks = wrapper.get('[data-testid="review-tasks"]')
    expect(tasks.text()).toContain('AI（助手·Ada）')
    expect(tasks.text()).toContain('已取消')
    expect(tasks.text()).toContain('完成标准：接口返回退货单')
    expect(tasks.text()).toContain('完成依据：—')
    expect(tasks.text()).toContain('林夏')
    expect(tasks.text()).toContain('完成标准：—')
    expect(tasks.text()).toContain('完成依据：页面已提交')
    const link = tasks.get('a[href="/projects/shop/tasks/REQ-003%2FT2"]')
    expect(link.text()).toBe('REQ-003/T2')
    expect(wrapper.text()).toContain('对账')
    const lists = wrapper.findAll('[data-testid="review-tasks"]')
    expect(lists).toHaveLength(1)
    wrapper.unmount()
  })
})

describe('release deployments', () => {
  it('lists production releases, including one recorded by an AI, and the empty state', async () => {
    const release = {
      ...review,
      phase: 'release',
      productionDeployments: [
        {
          id: 'd1',
          environmentId: 'e1',
          environment: '生产',
          purpose: 'production',
          version: 'v1.0',
          commit: 'abc1234',
          result: 'success',
          note: '已发到生产\n回滚点 abc',
          deployedAt: '2020-06-01T12:00:00Z',
          actorKind: 'agent',
          actorName: '开发助手',
          actorOwner: '林夏',
          requirements: [{ code: 'REQ-001', name: '收银' }],
        },
      ],
    }
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json(release)
        : shell(url),
    )
    const page = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(page.get('[data-testid="review-release"]').text()).toContain('生产'),
    )
    const table = page.get('[data-testid="review-release"]')
    const headers = table.findAll('th').map((item) => item.text())
    expect(headers).toEqual(['环境', '时间', '结果', '版本和提交', '谁记的', '说明'])
    expect(table.text()).toContain(showDateTime('2020-06-01T12:00:00Z'))
    expect(table.text()).not.toContain('昨天')
    expect(table.text()).toContain('成功')
    expect(table.text()).toContain('v1.0 abc1234')
    expect(table.text()).toContain('AI（开发助手·林夏）')
    expect(table.get('td.whitespace-pre-wrap').element.textContent).toContain(
      '已发到生产\n回滚点 abc',
    )
    expect(table.findAll('tbody td')[2]?.classes()).toContain('whitespace-nowrap')
    expect(table.findAll('tbody td')[0]?.classes()).toContain('whitespace-nowrap')
    page.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({ ...review, phase: 'release', productionDeployments: [] })
        : shell(url),
    )
    const empty = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    await vi.waitFor(() =>
      expect(empty.get('[data-testid="review-release"]').text()).toContain(
        '还没有记到生产环境的发布',
      ),
    )
    expect(empty.get('[data-testid="review-release"]').find('th').exists()).toBe(false)
    empty.unmount()
  })

  it('capitalizes the testing counts in English', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/reviews/00000000-0000-0000-0000-000000000030')
        ? json({
            ...review,
            phase: 'testing',
            testing: [
              {
                requirement: 'REQ-001',
                name: '退货',
                caseCount: 2,
                passed: 1,
                failed: 0,
                skipped: 0,
                pending: 1,
                passRate: 100,
                openBugs: 0,
              },
            ],
          })
        : shell(url),
    )
    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    const wrapper = await mountApp('/projects/shop/reviews/00000000-0000-0000-0000-000000000030')
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('Skipped 0'))
      expect(wrapper.text()).toContain('Not run 1')
      expect(wrapper.text()).not.toContain('skipped 0')
    } finally {
      wrapper.unmount()
      localStorage.removeItem('guanka.locale')
      i18n.global.locale.value = 'zh-CN'
    }
  })
})
