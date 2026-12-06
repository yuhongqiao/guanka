import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/docs/:docId',
  name: 'doc',
  component: () => import('./DocPage.vue'),
  meta: { title: 'nav.docs' },
}

export default route
