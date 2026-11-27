import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/requirements/:req',
  name: 'requirement',
  component: () => import('./RequirementPage.vue'),
}

export default route
