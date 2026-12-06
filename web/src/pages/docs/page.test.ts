import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

describe('docs page', () => {
  it('shows the empty copy and a document in its directory', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/docs')) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-000000000041',
              path: '方案/接口',
              title: '接口',
              updatedAt: '',
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).toContain('接口'))
    expect(page.get('[data-testid="doc-search"]').attributes('placeholder')).toBe('搜索标题或路径')
    expect(page.get('[data-testid="doc-search"]').attributes('aria-label')).toBe('搜索标题或路径')
    expect(page.get('.cell-clip').attributes('title')).toBe('接口')
    expect(page.text()).toContain('方案')
    page.unmount()
  })

  it('restores every document when the search box is cleared', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/docs')) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-000000000041',
              path: '方案/接口',
              title: '接口',
              updatedAt: '',
            },
            {
              id: '00000000-0000-0000-0000-000000000042',
              path: '方案/收银',
              title: '收银',
              updatedAt: '',
            },
          ],
          total: 2,
        })
      }
      return json({ items: [], total: 0, bound: false, issues: [], syncOk: false, changed: 0 })
    })
    const page = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(page.text()).toContain('接口'))
    expect(page.text()).toContain('收银')
    const search = page.get('[data-testid="doc-search"]')
    await search.setValue('接口')
    await search.trigger('keydown.enter')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).not.toContain('收银'))
    expect(page.text()).toContain('接口')
    await search.setValue('')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).toContain('收银'))
    expect(page.text()).toContain('接口')
    const router = page.vm.$.appContext.config.globalProperties.$router as {
      currentRoute: { value: { query: Record<string, unknown> } }
    }
    expect(router.currentRoute.value.query.q).toBeUndefined()
    page.unmount()
  })

  it('filters documents from the address bar', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/repo-docs')) {
        return json({
          bound: true,
          items: [{ path: '1_需求/收银.md', kind: 'doc', title: '收银', issues: [] }],
          total: 1,
          issues: [],
          syncOk: true,
          changed: 0,
        })
      }
      if (url.pathname.endsWith('/docs')) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-000000000041',
              path: '方案/接口',
              title: '接口',
              updatedAt: '',
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs?q=没有')
    await vi.waitFor(() => expect(page.text()).toContain('没有符合条件的在线文档。'))
    expect(page.text()).toContain('没有符合条件的仓库文档。')
    expect(page.text()).not.toContain('接口')
    expect(page.text()).not.toContain('收银')
    const creates = page.findAll('button').filter((button) => button.text() === '新建文档')
    expect(creates).toHaveLength(1)
    page.unmount()
  })

  it('shows loading, an error, and an unbound repository', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/repo-docs')) return new Promise<Response>(() => {})
      if (url.pathname.endsWith('/docs')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/repo-docs')) {
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      if (url.pathname.endsWith('/docs')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/repo-docs')) {
        return json({ bound: false, items: [], total: 0, issues: [], syncOk: false, changed: 0 })
      }
      if (url.pathname.endsWith('/docs')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有绑定仓库'))
    expect(empty.text()).toContain('还没有在线文档')
    empty.unmount()
  })

  it('opens a prototype in a sandbox and keeps its script off the page', async () => {
    const doc = {
      path: '1_需求/REQ-001-收银.md',
      kind: 'doc',
      title: '收银',
      html: '<p>验收标准</p>',
      body: '验收标准',
      requirements: [{ code: 'REQ-001', name: '收银' }],
      issues: [],
      previewUrl: '',
      downloadUrl: '/api/projects/shop/repo-docs/raw?path=req',
    }
    const prototype = {
      path: '2_原型/REQ-001-收银.html',
      kind: 'prototype',
      title: '收银原型',
      html: '',
      body: '<script>alert(1)</script>',
      requirements: [{ code: 'REQ-001', name: '收银' }],
      issues: [{ path: '2_原型/REQ-001-收银.html', rule: 'secret_file', message: 'move this' }],
      previewUrl: 'http://prototype.example/p/token/shop.html',
      downloadUrl: '/api/projects/shop/repo-docs/raw?path=proto',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/repo-docs/file')) {
        const path = url.searchParams.get('path')
        return json(path?.endsWith('.html') ? prototype : doc)
      }
      if (url.pathname.endsWith('/repo-docs')) {
        return json({
          bound: true,
          items: [
            {
              path: doc.path,
              kind: 'doc',
              title: '收银',
              requirements: ['REQ-001'],
              issues: [],
            },
            {
              path: prototype.path,
              kind: 'prototype',
              title: '收银原型',
              requirements: ['REQ-001'],
              issues: [{ rule: 'secret_file', message: 'move this' }],
            },
          ],
          total: 2,
          issues: [
            { path: '1_需求/REQ-009.md', rule: 'missing_requirement_file', message: 'missing' },
          ],
          syncedAt: '2026-11-30T01:00:00Z',
          syncOk: true,
          changed: 3,
        })
      }
      if (url.pathname.endsWith('/docs')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(page.text()).toContain('收银原型'))
    expect(page.text()).toContain('变更 3 个文件')
    expect(page.text()).toContain('已登记的需求还没有需求文件')
    expect(page.text()).toContain('请改放到项目的机密信息')
    expect(page.text()).not.toContain('move this')

    const open = page.findAll('a').find((item) => item.text().includes('收银原型'))
    await open?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).toContain('在沙箱里打开'))
    expect(page.text()).not.toContain('alert(1)')
    const button = page.findAll('button').find((item) => item.text() === '在沙箱里打开')
    await button?.trigger('click')
    const frame = page.get('iframe')
    expect(frame.attributes('sandbox')).toBe('allow-scripts')
    expect(frame.attributes('referrerpolicy')).toBe('no-referrer')
    expect(frame.attributes('src')).toBe('http://prototype.example/p/token/shop.html')

    prototype.previewUrl = ''
    const again = await mountApp(
      '/projects/shop/repo-docs/2_%E5%8E%9F%E5%9E%8B/REQ-001-%E6%94%B6%E9%93%B6.html',
    )
    await vi.waitFor(() => expect(again.text()).toContain('下载'))
    expect(again.find('iframe').exists()).toBe(false)
    again.unmount()

    const markdown = await mountApp(
      '/projects/shop/repo-docs/1_%E9%9C%80%E6%B1%82/REQ-001-%E6%94%B6%E9%93%B6.md',
    )
    await vi.waitFor(() => expect(markdown.text()).toContain('验收标准'))
    expect(markdown.html()).toContain('<p>验收标准</p>')
    expect(markdown.text()).not.toContain('alert(1)')
    markdown.unmount()
    page.unmount()
  })

  it('shows why the repository sync failed', async () => {
    const repo = (syncReason?: string) => ({
      bound: true,
      items: [],
      total: 0,
      issues: [],
      syncedAt: '2026-11-30T01:00:00Z',
      syncOk: false,
      changed: 0,
      ...(syncReason ? { syncReason } : {}),
    })
    const fetchRepo = (syncReason?: string) => {
      stubFetch((url) => {
        if (url.pathname === '/api/auth/me') return json(me)
        if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
        if (url.pathname === '/api/projects/shop') return json(project)
        if (url.pathname.endsWith('/repo-docs')) return json(repo(syncReason))
        if (url.pathname.endsWith('/docs')) return json({ items: [], total: 0 })
        return json({ items: [], total: 0 })
      })
    }
    fetchRepo('auth')
    const page = await mountApp('/projects/shop/docs')
    await vi.waitFor(() =>
      expect(page.text()).toContain('认证失败：检查凭据，或者确认它对这个仓库有读权限'),
    )
    expect(page.text()).not.toContain('变更')
    expect(page.text()).not.toContain('规范问题')
    page.unmount()

    fetchRepo()
    const old = await mountApp('/projects/shop/docs')
    await vi.waitFor(() => expect(old.text()).toContain('· 失败'))
    expect(old.text()).not.toContain('· 失败 ·')
    expect(old.text()).not.toContain('变更')
    expect(old.text()).not.toContain('认证失败')
    old.unmount()

    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    fetchRepo('network')
    const english = await mountApp('/projects/shop/docs')
    try {
      await vi.waitFor(() =>
        expect(english.text()).toContain(
          'Could not connect. Check the address, the network, or the certificate.',
        ),
      )
      expect(english.text()).not.toContain('files changed')
      expect(english.text()).not.toContain('spec issues')
    } finally {
      english.unmount()
      localStorage.removeItem('guanka.locale')
      i18n.global.locale.value = 'zh-CN'
    }
  })
})
