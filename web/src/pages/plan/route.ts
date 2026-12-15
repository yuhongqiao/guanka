import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/plan',
  name: 'plan',
  component: () => import('./PlanPage.vue'),
  meta: { title: 'nav.plan' },
}

export default route
