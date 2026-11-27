import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/reviews',
  name: 'reviews',
  component: () => import('./ReviewsPage.vue'),
}

export default route
