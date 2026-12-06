import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/backlog',
  name: 'backlog',
  component: () => import('./BacklogPage.vue'),
  meta: { title: 'nav.backlog' },
}

export default route
