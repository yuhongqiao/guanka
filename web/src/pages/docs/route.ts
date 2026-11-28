import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/docs',
  name: 'docs',
  component: () => import('./DocsPage.vue'),
  meta: { title: 'nav.docs' },
}

export default route
