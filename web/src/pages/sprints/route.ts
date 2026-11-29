import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/sprints',
  name: 'sprints',
  component: () => import('./SprintsPage.vue'),
}

export default route
