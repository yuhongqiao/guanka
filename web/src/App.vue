<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ConfirmHost from '@/components/ConfirmHost.vue'
import AppShell from '@/components/layout/AppShell.vue'
import ToastHost from '@/components/ToastHost.vue'
import { productName } from '@/lib/brand'
import { onAppKey } from '@/lib/keys'
import { succeeded } from '@/lib/toast'
import { prefersReducedMotion } from '@/lib/motion'

const localeKey = 'guanka.locale'
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const client = useQueryClient()

const saved = localStorage.getItem(localeKey)
if (saved === 'zh-CN' || saved === 'en') {
  locale.value = saved
}

watch(
  locale,
  (value) => {
    document.documentElement.lang = value
    localStorage.setItem(localeKey, value)
  },
  { immediate: true },
)

function toggleLocale() {
  locale.value = locale.value === 'zh-CN' ? 'en' : 'zh-CN'
}

const showShell = computed(() => route.meta.public !== true)

const { data: me } = useQuery({
  queryKey: ['me'],
  queryFn: () => call(api.GET('/api/auth/me')),
  enabled: computed(() => route.meta.public !== true),
})

const { data: authOptions } = useQuery({
  queryKey: ['auth-options'],
  queryFn: () => call(api.GET('/api/auth/options')),
  retry: false,
})
const brand = computed(() => productName(authOptions.value?.systemName, String(t('app.name'))))
watch(
  brand,
  (name) => {
    document.title = name
  },
  { immediate: true },
)

async function logout() {
  await call(api.POST('/api/auth/logout'))
  succeeded(String(t('done.loggedOut')))
  client.clear()
  await router.push({ name: 'login' })
}

let motionMedia: MediaQueryList | null = null

function syncMotion() {
  document.documentElement.dataset.motion = prefersReducedMotion() ? 'reduce' : 'full'
}

onMounted(() => {
  syncMotion()
  if (typeof window.matchMedia === 'function') {
    motionMedia = window.matchMedia('(prefers-reduced-motion: reduce)')
    motionMedia.addEventListener('change', syncMotion)
  }
  document.addEventListener('keydown', onAppKey)
})

onUnmounted(() => {
  motionMedia?.removeEventListener('change', syncMotion)
  document.removeEventListener('keydown', onAppKey)
})
</script>

<template>
  <AppShell v-if="showShell" :me="me" :brand="brand" @logout="logout">
    <RouterView v-slot="{ Component }">
      <Transition name="page">
        <div :key="route.path" class="page-frame">
          <component :is="Component" />
        </div>
      </Transition>
    </RouterView>
  </AppShell>
  <div v-else class="public-shell">
    <button type="button" class="lang-switch" @click="toggleLocale">
      {{ t('app.switchLanguage') }}
    </button>
    <div class="public-main">
      <RouterView v-slot="{ Component }">
        <Transition name="page">
          <div :key="route.path" class="page-frame">
            <component :is="Component" />
          </div>
        </Transition>
      </RouterView>
    </div>
  </div>
  <ToastHost />
  <ConfirmHost />
</template>
