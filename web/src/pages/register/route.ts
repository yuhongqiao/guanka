import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/register',
  name: 'register',
  meta: { public: true },
  component: () => import('./RegisterPage.vue'),
}

export default route
