<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AppShell from '@/components/layout/AppShell.vue'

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

async function logout() {
  await call(api.POST('/api/auth/logout'))
  client.clear()
  await router.push({ name: 'login' })
}
</script>

<template>
  <div :class="showShell ? 'app-grid' : 'public-shell'">
    <button type="button" class="lang-switch" @click="toggleLocale">
      {{ t('app.switchLanguage') }}
    </button>
    <AppShell v-if="showShell" :me="me" @logout="logout">
      <RouterView />
    </AppShell>
    <div v-else class="public-main">
      <RouterView />
    </div>
  </div>
</template>
