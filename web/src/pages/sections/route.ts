import type { RouteRecordRaw } from 'vue-router'
import SoonPage from './SoonPage.vue'

function soon(path: string, name: string, title: string): RouteRecordRaw {
  return { path, name, component: SoonPage, meta: { title } }
}

// Placeholder pages for the shell. The task that owns each screen replaces that route.
const route: RouteRecordRaw[] = [
  {
    path: '/portfolio',
    name: 'portfolio',
    redirect: { path: '/projects', query: { view: 'overview' } },
  },
  soon('/projects/:project/cases', 'tests', 'nav.tests'),
  soon('/projects/:project/reports', 'reports', 'nav.reports'),
  soon('/notifications', 'notifications', 'nav.bell'),
  soon('/admin/settings', 'admin', 'nav.admin'),
]

export default route
