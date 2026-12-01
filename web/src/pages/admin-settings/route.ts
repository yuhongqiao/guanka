import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/admin/settings',
  name: 'admin-settings',
  meta: { title: 'nav.adminSettings' },
  component: () => import('./AdminSettingsPage.vue'),
}

export default route
