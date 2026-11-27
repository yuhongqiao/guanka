import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project',
  name: 'board',
  component: () => import('./BoardPage.vue'),
}

export default route
