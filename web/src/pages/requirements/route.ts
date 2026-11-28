import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/requirements',
  name: 'requirements',
  component: () => import('./RequirementsPage.vue'),
  meta: { title: 'nav.requirements' },
}

export default route
