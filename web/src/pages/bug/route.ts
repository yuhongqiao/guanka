import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/bugs/:bugId',
  name: 'bug',
  component: () => import('./BugPage.vue'),
  meta: { title: 'nav.bugs' },
}

export default route
