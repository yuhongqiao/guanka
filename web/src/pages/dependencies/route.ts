import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/dependencies',
  name: 'dependencies',
  component: () => import('./DependenciesPage.vue'),
  meta: { title: 'nav.dependencies' },
}

export default route
