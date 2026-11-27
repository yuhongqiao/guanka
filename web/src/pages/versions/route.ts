import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/versions',
  name: 'versions',
  component: () => import('./VersionsPage.vue'),
}

export default route
