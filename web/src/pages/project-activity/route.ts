import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/activity',
  name: 'project-activity',
  component: () => import('./ActivityPage.vue'),
}

export default route
