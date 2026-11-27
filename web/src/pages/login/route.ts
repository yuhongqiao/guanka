import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/login',
  name: 'login',
  meta: { public: true },
  component: () => import('./LoginPage.vue'),
}

export default route
