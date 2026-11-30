import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/test-runs/:run',
  name: 'test-run',
  component: () => import('./RunPage.vue'),
  meta: { title: 'nav.runs' },
}

export default route
