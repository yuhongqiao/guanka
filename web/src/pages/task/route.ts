import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/tasks/:taskId',
  name: 'task',
  component: () => import('./TaskPage.vue'),
  meta: { title: 'nav.tasks' },
}

export default route
