import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/test-runs',
  name: 'test-runs',
  component: () => import('./RunsPage.vue'),
  meta: { title: 'nav.runs' },
}

export default route
