import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/cases/:case',
  name: 'case',
  component: () => import('./CasePage.vue'),
  meta: { title: 'nav.cases' },
}

export default route
