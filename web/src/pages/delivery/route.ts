import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/projects/:project/delivery',
    name: 'delivery-latest',
    component: () => import('./DeliveryPage.vue'),
  },
  {
    path: '/projects/:project/versions/:version/delivery',
    name: 'delivery',
    component: () => import('./DeliveryPage.vue'),
  },
]

export default routes
