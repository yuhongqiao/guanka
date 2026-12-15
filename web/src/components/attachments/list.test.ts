import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import { i18n } from '@/i18n'
import { json, stubFetch } from '@/test/mount'

const project = { code: 'shop', name: '门店', myRole: 'developer' }

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('attachment list', () => {
  it('opens an image in a new window and shows the file, person, and time', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/attachments')) {
        return json({
          items: [
            {
              id: 'a1',
              filename: '收银.png',
              contentType: 'image/png',
              sizeBytes: 32768,
              uploaderName: '林夏',
              createdAt: '2026-11-01',
            },
            {
              id: 'a2',
              filename: '说明.pdf',
              contentType: 'application/pdf',
              sizeBytes: 1190133,
              uploaderName: '周宁',
              createdAt: '2026-11-02',
            },
          ],
          total: 2,
        })
      }
      return json({ items: [], total: 0 })
    })
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(AttachmentList, {
      props: { project: 'shop', objectType: 'requirement', objectId: 'req-1' },
      global: { plugins: [i18n, [VueQueryPlugin, { queryClient }]] },
    })
    await vi.waitFor(() => expect(wrapper.text()).toContain('收银.png'))
    const image = wrapper.get('[data-testid="attachment-image"]')
    expect(image.attributes('href')).toBe('/api/projects/shop/attachments/a1')
    expect(image.attributes('target')).toBe('_blank')
    expect(image.attributes('rel')).toBe('noopener')
    expect(image.find('img').attributes('alt')).toBe('收银.png')
    expect(wrapper.text()).toContain('说明.pdf')
    expect(wrapper.text()).toContain('32 KB')
    expect(wrapper.text()).toContain('1.1 MB')
    await image.find('img').trigger('error')
    expect(wrapper.text()).toContain('暂时无法预览')
    expect(wrapper.get('a[download="收银.png"]').attributes('href')).toBe(
      '/api/projects/shop/attachments/a1',
    )
    expect(wrapper.text()).toContain('林夏')
    expect(wrapper.text()).toContain('周宁')
    expect(wrapper.text()).toContain('2026-11-01')
    expect(wrapper.text()).toContain('2026-11-02')
    wrapper.unmount()
  })

  function pasted(name: string) {
    const file = new File(['png'], name, { type: 'image/png' })
    const event = new Event('paste', { cancelable: true })
    Object.defineProperty(event, 'clipboardData', { value: { files: [file] } })
    window.dispatchEvent(event)
  }

  function posted() {
    return vi.mocked(fetch).mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      const method =
        call[0] instanceof Request ? call[0].method : (call[1] as RequestInit | undefined)?.method
      return url.includes('/attachments') && method === 'POST'
    })
  }

  it('keeps only unsent files on a multi-image failure and retries on the same object', async () => {
    const sent: string[] = []
    let reads = 0
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json(project)
      if (init?.body instanceof FormData) {
        const file = init.body.get('file') as File
        sent.push(String(init.body.get('objectId')) + ':' + file.name)
        if (sent.length === 2) return json({ error: { code: 'PAYLOAD_TOO_LARGE' } }, 413)
      } else reads++
      return json({ items: [], total: 0 })
    })
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(AttachmentList, {
      props: { project: 'shop', objectType: 'bug', objectId: 'bug-1' },
      global: { plugins: [i18n, [VueQueryPlugin, { queryClient }]] },
    })
    await vi.waitFor(() =>
      expect(wrapper.find('[data-testid="attachment-upload"]').exists()).toBe(true),
    )
    const files = ['a.png', 'b.png', 'log.txt'].map((name) => new File(['abc'], name))
    const event = new Event('paste', { cancelable: true })
    Object.defineProperty(event, 'clipboardData', { value: { files } })
    window.dispatchEvent(event)
    await vi.waitFor(() => expect(sent).toEqual(['bug-1:a.png', 'bug-1:b.png']))
    expect(wrapper.get('[role="alert"]').text()).toContain('b.png')
    expect(wrapper.get('[role="alert"]').text()).toContain('过大')
    expect(wrapper.text()).not.toContain('a.png')
    expect(wrapper.text()).toContain('log.txt')
    const replacement = wrapper.get('input[type=file]')
    Object.defineProperty(replacement.element, 'files', {
      value: [new File(['short'], 'small.png')],
    })
    await replacement.trigger('change')
    expect(wrapper.text()).not.toContain('b.png')
    expect(wrapper.text()).toContain('small.png')
    await wrapper.get('[data-testid="retry-files"]').trigger('click')
    await flushPromises()
    expect(sent).toEqual(['bug-1:a.png', 'bug-1:b.png', 'bug-1:small.png', 'bug-1:log.txt'])
    expect(reads).toBe(3)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('offers a retry instead of an empty list and keeps a guest read-only', async () => {
    let failed = true
    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'guest' })
      if (failed) return json({ error: { code: 'INTERNAL' } }, 500)
      return json({ items: [], total: 0 })
    })
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(AttachmentList, {
      props: { project: 'shop', objectType: 'requirement', objectId: 'req-1' },
      global: { plugins: [i18n, [VueQueryPlugin, { queryClient }]] },
    })
    await vi.waitFor(() => expect(wrapper.text()).toContain('服务暂时不可用'))
    expect(wrapper.text()).not.toContain('还没有附件')
    failed = false
    await wrapper.get('button').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没有附件'))
    expect(wrapper.find('input[type=file]').exists()).toBe(false)
    pasted('guest.png')
    await flushPromises()
    expect(posted()).toBe(false)
    wrapper.unmount()
  })

  it('uploads a pasted screenshot on an open project and ignores paste when it is closed', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json(project)
      return json({ items: [], total: 0 })
    })
    const openClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const open = mount(AttachmentList, {
      props: { project: 'shop', objectType: 'bug', objectId: 'bug-1' },
      global: { plugins: [i18n, [VueQueryPlugin, { queryClient: openClient }]] },
    })
    await vi.waitFor(() => expect(open.text()).toContain('也可以直接粘贴截图。'))
    pasted('shot.png')
    await flushPromises()
    expect(posted()).toBe(true)
    open.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return json({ items: [], total: 0 })
    })
    const closedClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const closed = mount(AttachmentList, {
      props: { project: 'shop', objectType: 'bug', objectId: 'bug-1' },
      global: { plugins: [i18n, [VueQueryPlugin, { queryClient: closedClient }]] },
    })
    await vi.waitFor(() =>
      expect(
        vi
          .mocked(fetch)
          .mock.calls.some((call) =>
            String(call[0] instanceof Request ? call[0].url : call[0]).includes(
              '/api/projects/shop',
            ),
          ),
      ).toBe(true),
    )
    await flushPromises()
    expect(closed.text()).not.toContain('也可以直接粘贴截图。')
    pasted('closed.png')
    await flushPromises()
    expect(posted()).toBe(false)
    closed.unmount()
  })
})
