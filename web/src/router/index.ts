import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { api, call, setUnauthorizedHandler } from '@/api/client'
import { queryClient } from '@/api/query'

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean
    admin?: boolean
    title?: string
  }
}

// Each page folder exports its route from route.ts, so adding a page never edits this file.
// A folder may export one route or a list of routes.
const pageRoutes = import.meta.glob<{ default: RouteRecordRaw | RouteRecordRaw[] }>(
  '../pages/*/route.ts',
  { eager: true },
)

export const routes: RouteRecordRaw[] = Object.values(pageRoutes).flatMap((module) =>
  Array.isArray(module.default) ? module.default : [module.default],
)

export const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach(async (to) => {
  if (to.meta.public === true) return true
  try {
    await queryClient.ensureQueryData({
      queryKey: ['me'],
      queryFn: () => call(api.GET('/api/auth/me')),
    })
    return true
  } catch {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
})

setUnauthorizedHandler(() => {
  queryClient.clear()
  if (router.currentRoute.value.meta.public === true) return
  const redirect = router.currentRoute.value.fullPath
  void router.push({ name: 'login', query: { redirect } })
})
