import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/org/users',
  name: 'org-users',
  meta: { title: 'nav.users' },
  component: () => import('./UsersPage.vue'),
}

export default route
