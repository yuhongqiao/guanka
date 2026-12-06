import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import type { components } from '@/api/schema'
import { i18n } from '@/i18n'
import HomePage from './HomePage.vue'

type PhasesBody = components['schemas']['PhasesBody']

const phases: PhasesBody = {
  phases: (
    ['requirement', 'prototype', 'design', 'development', 'testing', 'release'] as const
  ).map((key, order) => ({ key, order })),
  statuses: ['not_started', 'in_progress', 'pending_review', 'passed', 'blocked', 'skipped'],
}

function mountPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return mount(HomePage, { global: { plugins: [i18n, [VueQueryPlugin, { queryClient }]] } })
}

function stubFetch(status: number, body: unknown) {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status,
          headers: { 'Content-Type': 'application/json' },
        }),
    ),
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('HomePage', () => {
  it('shows loading while the request has not returned', async () => {
    vi.useFakeTimers()
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise(() => {})),
    )
    const wrapper = mountPage()
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.text()).toContain('加载中')
    vi.useRealTimers()
  })

  it('lists the six phases from the API, in order', async () => {
    stubFetch(200, phases)
    const wrapper = mountPage()
    await vi.waitFor(() => expect(wrapper.findAll('[data-testid="phase"]')).toHaveLength(6))
    expect(wrapper.findAll('[data-testid="phase"]').map((li) => li.text())).toEqual([
      '需求',
      '原型',
      '方案',
      '开发',
      '测试',
      '上线',
    ])
  })

  it('shows the API error message when the request fails', async () => {
    stubFetch(500, { error: { code: 'INTERNAL', message: 'boom' } })
    const wrapper = mountPage()
    await vi.waitFor(() => expect(wrapper.text()).toContain('加载失败：boom'))
  })
})
