import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/projects/:project/docs',
    name: 'docs',
    component: () => import('./DocsPage.vue'),
    meta: { title: 'nav.docs' },
  },
  {
    path: '/projects/:project/repo-docs/:docPath(.*)',
    name: 'repo-docs',
    component: () => import('./DocsPage.vue'),
    meta: { title: 'nav.docs' },
  },
]

export default routes
