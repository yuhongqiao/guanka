import type { RouteRecordRaw } from 'vue-router'

const route: RouteRecordRaw = {
  path: '/projects/:project/onboarding',
  name: 'onboarding',
  component: () => import('./OnboardingPage.vue'),
  meta: { title: 'nav.onboarding' },
}

export default route
