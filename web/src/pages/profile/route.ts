import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/profile',
  name: 'profile',
  meta: { title: 'nav.profile' },
  component: () => import('./ProfilePage.vue'),
}

export default route
