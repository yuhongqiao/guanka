import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/admin/system',
  name: 'admin-system',
  meta: { title: 'nav.adminSystem' },
  component: () => import('./AdminSystemPage.vue'),
}

export default route
