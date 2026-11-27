import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/',
  name: 'home',
  component: () => import('./HomePage.vue'),
}

export default route
