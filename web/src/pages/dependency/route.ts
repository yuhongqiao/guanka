import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/dependencies/:dependencyId',
  name: 'dependency',
  component: () => import('./DependencyPage.vue'),
  meta: { title: 'nav.dependencies' },
}

export default route
