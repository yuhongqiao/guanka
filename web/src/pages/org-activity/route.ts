import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/org/activity',
  name: 'org-activity',
  meta: { title: 'nav.company' },
  component: () => import('./ActivityPage.vue'),
}

export default route
