import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { DOMWrapper, mount, type VueWrapper } from '@vue/test-utils'
import { vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '@/App.vue'
import { i18n } from '@/i18n'
import { routes } from '@/router'

export const me = {
  id: '00000000-0000-0000-0000-000000000001',
  email: 'ada@example.com',
  name: 'Ada',
  isAdmin: true,
  status: 'active',
}

export function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

export function requestURL(input: RequestInfo | URL) {
  const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
  return new URL(raw, 'http://localhost')
}

/** Install a fetch stub that answers from the URL. */
export function stubFetch(handler: (url: URL, init?: RequestInit) => Response | Promise<Response>) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const method = init?.method ?? (input instanceof Request ? input.method : 'GET')
      let body = init?.body
      if (body === undefined && input instanceof Request) body = await input.clone().text()
      return handler(requestURL(input), { ...init, method, body })
    }),
  )
}

export function overlayPanel(root: ParentNode, label: string) {
  const node = [...root.querySelectorAll<HTMLElement>('[data-overlay]')].find(
    (item) => item.getAttribute('aria-label') === label,
  )
  if (!node) throw new Error(`missing overlay ${label}`)
  return node
}

/** Confirm dialogs portal to document.body, outside the mounted wrapper. */
export function confirmButton(id: 'confirm-cancel' | 'confirm-action') {
  const node = document.querySelector(`[data-testid="${id}"]`)
  if (!(node instanceof Element)) throw new Error(`missing ${id}`)
  return new DOMWrapper(node)
}

export async function mountApp(path: string, queryClient?: QueryClient): Promise<VueWrapper> {
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()
  const client = queryClient ?? new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return mount(App, {
    global: { plugins: [i18n, router, [VueQueryPlugin, { queryClient: client }]] },
  })
}
