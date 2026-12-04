import { describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { queryClient } from '@/api/query'
import { router, routes } from './index'

const modules = import.meta.glob<{ default?: RouteRecordRaw | RouteRecordRaw[] }>(
  '../pages/*/route.ts',
  { eager: true },
)

describe('page routes', () => {
  it('gives every route.ts a default export the router can mount', () => {
    expect(Object.keys(modules).length).toBeGreaterThan(0)
    for (const [path, module] of Object.entries(modules)) {
      const exported = module.default
      const list = Array.isArray(exported) ? exported : [exported]
      expect(list.length, path).toBeGreaterThan(0)
      for (const route of list) {
        expect(route, path).toBeTruthy()
        expect(typeof route?.path, path).toBe('string')
        expect(route?.path.length, path).toBeGreaterThan(0)
        expect(route?.component ?? route?.redirect, path).toBeTruthy()
      }
    }
  })

  it('sends a signed-out visit to the login page and keeps the path', async () => {
    queryClient.clear()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        return new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'no' } }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        })
      }),
    )
    try {
      await router.push('/projects/shop')
      expect(router.currentRoute.value.name).toBe('login')
      expect(router.currentRoute.value.query.redirect).toBe('/projects/shop')
    } finally {
      queryClient.clear()
      vi.unstubAllGlobals()
    }
  })

  it('keeps the home page and shows an unknown path as not found', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/')
    expect(router.currentRoute.value.name).toBe('my')
    await router.push('/no/such/page')
    expect(router.currentRoute.value.name).toBe('not-found')
  })
})
