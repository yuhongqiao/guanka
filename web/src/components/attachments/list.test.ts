import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { mount } from '@vue/test-utils'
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
              uploaderName: '林夏',
              createdAt: '2026-11-01',
            },
            {
              id: 'a2',
              filename: '说明.pdf',
              contentType: 'application/pdf',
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
    expect(wrapper.text()).toContain('林夏')
    expect(wrapper.text()).toContain('周宁')
    expect(wrapper.text()).toContain('2026-11-01')
    expect(wrapper.text()).toContain('2026-11-02')
    wrapper.unmount()
  })
})
