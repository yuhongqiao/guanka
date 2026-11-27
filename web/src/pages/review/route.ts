import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/reviews/:reviewId',
  name: 'review',
  component: () => import('./ReviewPage.vue'),
}

export default route
