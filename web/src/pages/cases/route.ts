import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/cases',
  name: 'cases',
  component: () => import('./CasesPage.vue'),
  meta: { title: 'nav.cases' },
}

export default route
