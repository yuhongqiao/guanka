import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/sprints/:sprintId',
  name: 'sprint',
  component: () => import('./SprintPage.vue'),
}

export default route
