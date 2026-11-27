import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects',
  name: 'projects',
  component: () => import('./ProjectsPage.vue'),
}

export default route
