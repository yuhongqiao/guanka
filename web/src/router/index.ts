import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

// Each page folder exports its route from route.ts, so adding a page never edits this file.
const pageRoutes = import.meta.glob<{ default: RouteRecordRaw }>('../pages/*/route.ts', {
  eager: true,
})

export const routes: RouteRecordRaw[] = Object.values(pageRoutes).map((module) => module.default)

export const router = createRouter({ history: createWebHistory(), routes })
