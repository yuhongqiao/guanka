import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/org/users',
    name: 'org-users',
    meta: { title: 'nav.users' },
    component: () => import('./UsersPage.vue'),
  },
  {
    path: '/org/users/:userId',
    name: 'org-user',
    meta: { title: 'nav.users' },
    component: () => import('./UserPage.vue'),
  },
]

export default routes
