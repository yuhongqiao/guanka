import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/projects/:project/master-docs/compare',
    name: 'master-docs-compare',
    component: () => import('./ComparePage.vue'),
    meta: { title: 'nav.masterDocs' },
  },
  {
    path: '/projects/:project/master-docs',
    name: 'master-docs',
    component: () => import('./MasterDocsPage.vue'),
    meta: { title: 'nav.masterDocs' },
  },
]

export default routes
