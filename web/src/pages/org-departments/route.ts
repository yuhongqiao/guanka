import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/org/departments',
  name: 'org-departments',
  meta: { title: 'nav.departments' },
  component: () => import('./DepartmentsPage.vue'),
}

export default route
