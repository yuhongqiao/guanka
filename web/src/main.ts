import { VueQueryPlugin } from '@tanstack/vue-query'
import { createApp } from 'vue'
import { queryClient } from './api/query'
import App from './App.vue'
import { i18n } from './i18n'
import { router } from './router'
import './styles/main.css'

// Wait until the first route is settled. Mounting earlier paints a private page,
// that page's 401 clears the cache, and the login page loses the public options.
const app = createApp(App).use(router).use(i18n).use(VueQueryPlugin, { queryClient })
void router.isReady().then(() => {
  app.mount('#app')
})
