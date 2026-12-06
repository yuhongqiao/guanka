import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from './App.vue'
import { i18n } from './i18n'
import { routes } from './router'

const localeKey = 'guanka.locale'

async function mountAt(path: string) {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () =>
        new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'sign in' } }), {
          status: 401,
        }),
    ),
  )
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return mount(App, { global: { plugins: [i18n, router, [VueQueryPlugin, { queryClient }]] } })
}

beforeEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  document.documentElement.lang = 'zh-CN'
})

afterEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  vi.unstubAllGlobals()
})

describe('App', () => {
  it('sets the document language on startup and when the language changes', async () => {
    const wrapper = await mountAt('/no/such/page')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(wrapper.text()).toContain('页面不存在')
    const home = wrapper.findAll('a').find((link) => link.text().includes('回到工作台'))
    expect(home?.attributes('href')).toBe('/my')

    const language = wrapper.findAll('button').find((button) => button.text() === 'English')
    await language?.trigger('click')
    expect(document.documentElement.lang).toBe('en')
    expect(localStorage.getItem(localeKey)).toBe('en')
    expect(wrapper.text()).toContain('Page not found')
    expect(wrapper.text()).toContain('Back to the workbench')
  })

  it('restores the saved language before the first paint', async () => {
    localStorage.setItem(localeKey, 'en')
    const wrapper = await mountAt('/no/such/page')
    expect(document.documentElement.lang).toBe('en')
    expect(wrapper.text()).toContain('Page not found')
  })
})
