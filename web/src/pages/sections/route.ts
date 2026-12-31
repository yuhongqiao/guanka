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
  soon('/projects/:project/reports', 'reports', 'nav.reports'),
  {
    path: '/notifications',
    name: 'notifications',
    component: () => import('../notifications/NotificationList.vue'),
    meta: { title: 'nav.bell' },
  },
]

export default route
