import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/users',
  name: 'users',
  meta: { admin: true },
  component: () => import('./UsersPage.vue'),
}

export default route
