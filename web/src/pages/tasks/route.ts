import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/tasks',
  name: 'tasks',
  component: () => import('./TasksPage.vue'),
  meta: { title: 'nav.tasks' },
}

export default route
