import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/bugs',
  name: 'bugs',
  component: () => import('./BugsPage.vue'),
  meta: { title: 'nav.bugs' },
}

export default route
