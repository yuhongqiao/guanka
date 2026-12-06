import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  myRole: 'manager',
}

const actor = { kind: 'human', name: 'Ada' }
const agent = { kind: 'agent', name: '店员', ownerName: 'Ada' }

function version(extra: Record<string, unknown>) {
  return {
    format: 'markdown',
    note: '',
    requirements: [] as string[],
    submitter: actor,
    createdAt: '2026-11-01T00:00:00Z',
    ...extra,
  }
}

const requirements = version({
  version: 2,
  note: '覆盖全部',
  html: '<p>你好</p>',
  body: '<script>alert(1)</script>',
  requirements: ['REQ-001'],
  submitter: agent,
  createdAt: '2026-11-20T00:00:00Z',
})
const first = version({
  version: 1,
  note: '第一版',
  html: '<p>第一版正文</p>',
  requirements: ['REQ-001'],
})
const prototype = version({
  version: 1,
  format: 'zip',
  note: '原型',
  fileName: 'proto.zip',
  fileSize: 1200,
  downloadUrl: '/api/projects/shop/master-docs/prototype/versions/1/file',
})
const plan = version({
  version: 1,
  format: 'pdf',
  note: '测试方案',
  fileName: 'plan.pdf',
  fileSize: 2048,
  downloadUrl: '/api/projects/shop/master-docs/test_plan/versions/1/file',
})

const baseline = {
  id: 'b1',
  name: 'v1.0 方案签字',
  at: '2026-11-26T00:00:00Z',
  trigger: 'design_passed',
  version: 'v1.0',
  actor,
  docs: [],
}

function kind(name: string, current: unknown, history: unknown[]) {
  return { kind: name, current, history }
}

const live = {
  viewing: 'current',
  baseline: null,
  baselines: [baseline],
  allowedActions: ['submit', 'baseline'],
  prototypePreview: false,
  docs: [
    kind('requirements', requirements, [requirements, first]),
    kind('prototype', prototype, [prototype]),
    kind('design', null, []),
    kind('test_plan', plan, [plan]),
  ],
  requirements: {
    version: [
      {
        code: 'REQ-001',
        name: '收银',
        phase: 'design',
        status: 'passed',
        children: [
          {
            code: 'REQ-003',
            name: '退货',
            phase: 'design',
            status: 'in_progress',
            relation: 'change',
            children: [],
          },
        ],
      },
    ],
    pool: [],
  },
  testing: [
    {
      code: 'REQ-001',
      name: '收银',
      cases: 2,
      run: 'TR-1',
      passed: 1,
      failed: 1,
      passRate: 50,
      openBugs: 1,
    },
  ],
}

const empty = {
  ...live,
  baselines: [],
  allowedActions: [],
  docs: ['requirements', 'prototype', 'design', 'test_plan'].map((name) => kind(name, null, [])),
  requirements: { version: [], pool: [] },
  testing: [],
}

function shell(url: URL) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('master documents page', () => {
  it('shows loading, an error, and the empty copy', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/master-docs') ? new Promise<Response>(() => {}) : shell(url),
    )
    const loading = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url) =>
      url.pathname.endsWith('/master-docs')
        ? json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
        : shell(url),
    )
    const failed = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url) => (url.pathname.endsWith('/master-docs') ? json(empty) : shell(url)))
    const blank = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() => expect(blank.text()).toContain('还没有需求说明'))
    expect(blank.text()).toContain('submit_master_doc')
    expect(blank.text()).not.toContain('打基线')
    expect(blank.text()).not.toContain('上传新版本')
    const hrefs = blank.findAll('a.side-link').map((item) => item.attributes('href'))
    const master = hrefs.indexOf('/projects/shop/master-docs')
    const docs = hrefs.indexOf('/projects/shop/docs')
    expect(master).toBeGreaterThan(-1)
    expect(master).toBeLessThan(docs)
    expect(blank.text()).not.toContain('已交付')
    blank.unmount()
  })

  it('lists requirements whose release gate has passed', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/master-docs')
        ? json({
            ...empty,
            requirements: {
              version: [],
              pool: [],
              delivered: [{ code: 'REQ-001', name: '收银', version: 'v1.0' }],
            },
          })
        : shell(url),
    )
    const wrapper = await mountApp('/projects/shop/master-docs?kind=requirements')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="delivered"]').text()).toContain('已交付'),
    )
    expect(wrapper.text()).toContain('REQ-001 收银 · v1.0')
    expect(wrapper.get('.cell-clip').attributes('title')).toBe('收银')
    expect(wrapper.text()).not.toContain('需求全集还是空的')
    wrapper.unmount()
  })

  it('shows a version, compares it, and submits the next one', async () => {
    const posts: { path: string; body: string; header?: string }[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/master-docs/compare')) {
        return json({
          leftLabel: 'v1.0 方案签字',
          rightLabel: 'current',
          docs: [
            {
              kind: 'design',
              left: first,
              right: requirements,
              lines: [
                { op: 'same', text: '收银' },
                { op: 'add', text: '再做退货' },
              ],
            },
          ],
          requirements: [
            {
              code: 'REQ-003',
              name: '退货',
              kind: 'added',
              childrenBefore: [],
              childrenAfter: [],
            },
          ],
        })
      }
      if (init?.method === 'POST' && url.pathname.includes('/master-docs/')) {
        posts.push({ path: url.pathname, body: String(init.body ?? '') })
        return json(requirements)
      }
      if (url.pathname.endsWith('/baselines') && init?.method === 'POST') {
        posts.push({ path: url.pathname, body: String(init.body ?? '') })
        return json(baseline)
      }
      if (url.pathname.endsWith('/master-docs')) {
        if (url.searchParams.get('baseline') === 'b1') {
          return json({ ...live, viewing: 'b1', baseline })
        }
        return json(live)
      }
      return shell(url)
    })
    const page = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() => expect(page.get('[data-testid="doc-preview"]').text()).toContain('你好'))
    const preview = page.get('[data-testid="doc-preview"]')
    expect(preview.html()).toContain('<p>你好</p>')
    expect(preview.html()).not.toContain('<script')
    expect(page.text()).toContain('AI（店员·Ada）')
    expect(page.text()).toContain('REQ-001')
    expect(page.text()).toContain('退货')

    const design = page.findAll('button[role="tab"]').find((item) => item.text() === '开发方案')
    await design?.trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('还没有开发方案'))
    await page
      .findAll('button[role="tab"]')
      .find((item) => item.text() === '原型')
      ?.trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('下载查看'))
    await page
      .findAll('button[role="tab"]')
      .find((item) => item.text() === '测试情况')
      ?.trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('TR-1'))
    expect(page.text()).toContain('50%')
    await page
      .findAll('button[role="tab"]')
      .find((item) => item.text() === '需求')
      ?.trigger('click')
    await vi.waitFor(() => expect(page.get('[data-testid="history"]').text()).toContain('第一版'))

    const history = page.get('[data-testid="history"]')
    const firstRow = history.findAll('li').find((item) => item.text().includes('第一版'))
    expect(firstRow?.html()).toContain('version=1')
    expect(firstRow?.html()).toContain('leftVersion=1')
    expect(firstRow?.html()).toContain('rightVersion=2')
    expect(firstRow?.text()).toContain('查看')
    expect(firstRow?.text()).toContain('和当前对比')

    await page.get('[data-testid="upload-open"]').trigger('click')
    const submit = page.get('[data-testid="upload-submit"]')
    expect(submit.attributes('disabled')).toBeDefined()
    await page.get('#master-note').setValue('改了说明')
    expect(page.get('[data-testid="upload-submit"]').attributes('disabled')).toBeDefined()
    await page.get('#master-body').setValue('正文')
    expect(page.get('[data-testid="upload-submit"]').attributes('disabled')).toBeUndefined()
    const input = page.get('[data-testid="master-file"]')
    const uploaded = new File(['# 方案'], '方案.md', { type: 'text/markdown' })
    Object.defineProperty(input.element, 'files', { configurable: true, value: [uploaded] })
    await input.trigger('change')
    expect(page.get('[data-testid="upload-submit"]').attributes('disabled')).toBeUndefined()
    Object.defineProperty(input.element, 'files', { configurable: true, value: [] })
    await input.trigger('change')
    await page.get('[data-testid="upload-form"]').trigger('submit')
    await flushPromises()
    expect(posts.some((item) => item.body.includes('改了说明') && item.body.includes('正文'))).toBe(
      true,
    )

    await page.get('[data-testid="baseline-open"]').trigger('click')
    expect(page.get('[data-testid="baseline-hint"]').text()).toBe(
      '会记下四类主文档现在的版本：需求说明 v2、原型 v1、开发方案 —、测试方案 v1。',
    )
    expect(page.get('[data-testid="baseline-submit"]').attributes('disabled')).toBeDefined()
    await page.get('[data-testid="baseline-name"]').setValue('v1.1')
    await page
      .get('[data-testid="baseline-name"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(
      posts.some((item) => item.path.endsWith('/baselines') && item.body.includes('v1.1')),
    ).toBe(true)
    await vi.waitFor(() => expect(page.find('[data-stamp="pass"]').exists()).toBe(true))

    page.unmount()
    const older = await mountApp('/projects/shop/master-docs?kind=requirements&version=1')
    await vi.waitFor(() =>
      expect(older.get('[data-testid="doc-preview"]').text()).toContain('第一版正文'),
    )
    older.unmount()

    const again = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() =>
      expect(again.get('[data-testid="doc-preview"]').text()).toContain('你好'),
    )
    await again.get('[data-testid="baseline-select"]').setValue('b1')
    await vi.waitFor(() => expect(again.text()).toContain('正在看基线 v1.0 方案签字'))
    const back = again.findAll('button').find((item) => item.text() === '回到当前版本')
    await back?.trigger('click')
    await vi.waitFor(() =>
      expect(again.find('[data-testid="baseline-banner"]').exists()).toBe(false),
    )
    again.unmount()
  })

  it('starts online editing from the current markdown, and stays blank for a file', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/master-docs/requirements/versions/2/file')) {
        return new Response('# 需求说明\n', {
          status: 200,
          headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
        })
      }
      if (url.pathname.endsWith('/master-docs')) return json(live)
      return shell(url)
    })
    const page = await mountApp('/projects/shop/master-docs')
    await vi.waitFor(() => page.get('[data-testid="upload-open"]'))
    await page.get('[data-testid="upload-open"]').trigger('click')
    await vi.waitFor(() =>
      expect((page.get('#master-body').element as HTMLTextAreaElement).value).toContain(
        '# 需求说明',
      ),
    )
    expect(page.find('[data-testid="file-start"]').exists()).toBe(false)
    page.unmount()

    const file = await mountApp('/projects/shop/master-docs?kind=prototype')
    await vi.waitFor(() => file.get('[data-testid="upload-open"]'))
    await file.get('[data-testid="upload-open"]').trigger('click')
    await vi.waitFor(() =>
      expect(file.get('[data-testid="file-start"]').text()).toContain(
        '当前版本是文件（proto.zip）',
      ),
    )
    expect((file.get('#master-body').element as HTMLTextAreaElement).value).toBe('')
    file.unmount()

    const blank = await mountApp('/projects/shop/master-docs?kind=design')
    await vi.waitFor(() => blank.get('[data-testid="upload-open"]'))
    await blank.get('[data-testid="upload-open"]').trigger('click')
    await flushPromises()
    expect((blank.get('#master-body').element as HTMLTextAreaElement).value).toBe('')
    expect(blank.find('[data-testid="file-start"]').exists()).toBe(false)
    blank.unmount()
  })

  it('compares two baselines and asks for a choice first', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/master-docs/compare')) {
        return json({
          leftLabel: 'v1.0 方案签字',
          rightLabel: 'current',
          docs: [
            {
              kind: 'design',
              left: { ...first, format: 'markdown' },
              right: { ...requirements, format: 'markdown' },
              lines: [{ op: 'add', text: '再做退货' }],
            },
            { kind: 'prototype', left: null, right: null, lines: [] },
          ],
          requirements: [
            {
              code: 'REQ-003',
              name: '退货',
              kind: 'added',
              childrenBefore: [],
              childrenAfter: [],
            },
          ],
        })
      }
      if (url.pathname.endsWith('/master-docs')) return json(live)
      return shell(url)
    })
    const pick = await mountApp('/projects/shop/master-docs/compare')
    await vi.waitFor(() => expect(pick.text()).toContain('先选择要对比的两边'))
    expect((pick.get('#compare-kind').element as HTMLSelectElement).value).toBe('requirements')
    const kindLabel = pick.get('label[for="compare-kind"]')
    expect(kindLabel.text()).toBe('类别')
    expect(kindLabel.attributes('for')).toBe('compare-kind')
    expect(pick.text()).toContain('当前版本')
    expect(pick.text()).toContain('v1.0 方案签字')
    pick.unmount()

    const page = await mountApp('/projects/shop/master-docs/compare?left=b1&right=current')
    await vi.waitFor(() => expect(page.text()).toContain('再做退货'))
    expect(page.get('[data-testid="compare-neither"]').text()).toContain('两边都没有')
    expect(page.get('[data-testid="compare-lines"]').html()).toContain('text-success')
    expect(page.text()).toContain('新增 REQ-003 退货')
    expect(page.text()).toContain('当前版本')
    page.unmount()
  })

  it('opens and downloads a prototype preview, and only offers download without one', async () => {
    const preview = 'https://preview.example.com/proto/shop'
    const file = '/api/projects/shop/master-docs/prototype/versions/1/file'
    stubFetch((url) => {
      if (url.pathname.endsWith('/master-docs')) {
        return json({
          ...live,
          prototypePreview: true,
          docs: live.docs.map((item) =>
            item.kind === 'prototype'
              ? {
                  ...item,
                  current: { ...prototype, previewUrl: preview, downloadUrl: file },
                }
              : item,
          ),
        })
      }
      return shell(url)
    })
    const page = await mountApp('/projects/shop/master-docs?kind=prototype')
    await vi.waitFor(() =>
      expect(page.get('[data-testid="prototype-open"]').text()).toContain('在新窗口打开'),
    )
    const open = page.get('[data-testid="prototype-open"]')
    expect(open.attributes('href')).toBe(preview)
    expect(open.attributes('target')).toBe('_blank')
    expect(open.attributes('rel')).toBe('noopener noreferrer')
    const download = page.get('[data-testid="prototype-download"]')
    expect(download.attributes('href')).toBe(file)
    expect(download.text()).toBe('下载')
    const frame = page.get('iframe')
    expect(frame.attributes('src')).toBe(preview)
    expect(frame.classes()).toContain('h-[70vh]')
    expect(frame.classes()).toContain('min-h-[480px]')
    expect(page.text()).not.toContain('下载查看')
    page.unmount()

    stubFetch((url) => (url.pathname.endsWith('/master-docs') ? json(live) : shell(url)))
    const plain = await mountApp('/projects/shop/master-docs?kind=prototype')
    await vi.waitFor(() => expect(plain.text()).toContain('下载查看'))
    expect(plain.find('[data-testid="prototype-open"]').exists()).toBe(false)
    expect(plain.find('iframe').exists()).toBe(false)
    expect(
      plain.get('a[href="/api/projects/shop/master-docs/prototype/versions/1/file"]').text(),
    ).toContain('proto.zip')
    plain.unmount()
  })
})
