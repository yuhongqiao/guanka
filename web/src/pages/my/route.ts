import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/my',
  name: 'my',
  component: () => import('./MyPage.vue'),
}

export default route
