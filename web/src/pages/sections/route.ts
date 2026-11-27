import type { RouteRecordRaw } from 'vue-router'
import SoonPage from './SoonPage.vue'

function soon(path: string, name: string, title: string): RouteRecordRaw {
  return { path, name, component: SoonPage, meta: { title } }
}

// Placeholder pages for the shell. The task that owns each screen replaces that route.
const route: RouteRecordRaw[] = [
  soon('/my', 'my', 'nav.my'),
  soon('/portfolio', 'portfolio', 'nav.portfolio'),
  soon('/projects/:project/requirements', 'requirements', 'nav.requirements'),
  soon('/projects/:project/tasks', 'tasks', 'nav.tasks'),
  soon('/projects/:project/bugs', 'bugs', 'nav.bugs'),
  soon('/projects/:project/cases', 'tests', 'nav.tests'),
  soon('/projects/:project/docs', 'docs', 'nav.docs'),
  soon('/projects/:project/reports', 'reports', 'nav.reports'),
  soon('/projects/:project/blockers', 'blockers', 'nav.blockers'),
  soon('/projects/:project/activity', 'activity', 'nav.activity'),
  soon('/profile', 'profile', 'nav.profile'),
  soon('/notifications', 'notifications', 'nav.bell'),
  soon('/admin/settings', 'admin', 'nav.admin'),
]

export default route
