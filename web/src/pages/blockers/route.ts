import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/blockers',
  name: 'blockers',
  component: () => import('./BlockersPage.vue'),
}

export default route
