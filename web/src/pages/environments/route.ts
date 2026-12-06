import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/environments',
  name: 'environments',
  component: () => import('./EnvironmentsPage.vue'),
  meta: { title: 'nav.environments' },
}

export default route
