<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AppShell from '@/components/layout/AppShell.vue'
import Button from '@/components/ui/button.vue'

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
  <div class="min-h-screen bg-neutral-50 text-neutral-900">
    <header class="sticky top-0 z-20 border-b border-neutral-800 bg-neutral-950 text-neutral-100">
      <div class="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
        <RouterLink
          to="/projects"
          class="flex items-center gap-2.5 font-semibold tracking-tight text-white"
        >
          <span
            class="grid size-7 place-items-center rounded-md bg-orange-700 text-sm text-white"
            aria-hidden="true"
            >关</span
          >
          {{ t('app.name') }}
        </RouterLink>
        <div class="flex items-center gap-3 text-sm">
          <button
            type="button"
            class="rounded-full px-3 py-1 text-neutral-300 hover:bg-white/10 hover:text-white"
            @click="toggleLocale"
          >
            {{ t('app.switchLanguage') }}
          </button>
          <RouterLink v-if="me?.isAdmin" to="/users" class="text-neutral-300 hover:text-white">{{
            t('users.title')
          }}</RouterLink>
          <span v-if="me" class="text-neutral-300">{{ me.name }}</span>
          <Button v-if="me" variant="ghost" @click="logout">{{ t('actions.logout') }}</Button>
        </div>
      </div>
    </header>
    <main>
      <AppShell v-if="showShell" :me="me" @logout="logout">
        <RouterView />
      </AppShell>
      <RouterView v-else />
    </main>
  </div>
</template>
