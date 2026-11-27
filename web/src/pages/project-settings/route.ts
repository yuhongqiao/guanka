import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/settings',
  name: 'project-settings',
  component: () => import('./ProjectSettingsPage.vue'),
}

export default route
