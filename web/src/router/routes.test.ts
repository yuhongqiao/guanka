import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { routes } from './index'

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

  it('keeps the home page and shows an unknown path as not found', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/')
    expect(router.currentRoute.value.name).toBe('projects')
    await router.push('/no/such/page')
    expect(router.currentRoute.value.name).toBe('not-found')
  })
})
