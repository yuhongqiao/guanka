import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/:pathMatch(.*)*',
  name: 'not-found',
  component: () => import('./NotFoundPage.vue'),
}

export default route
