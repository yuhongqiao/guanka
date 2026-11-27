<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

function toggleLocale() {
  locale.value = locale.value === 'zh-CN' ? 'en' : 'zh-CN'
}
</script>

<template>
  <div class="min-h-screen bg-neutral-50 text-neutral-900">
    <header class="flex items-center justify-between border-b bg-white px-6 py-3">
      <RouterLink to="/" class="font-semibold">{{ t('app.name') }}</RouterLink>
      <button
        type="button"
        class="text-sm text-neutral-600 hover:text-neutral-900"
        @click="toggleLocale"
      >
        {{ t('app.switchLanguage') }}
      </button>
    </header>
    <main>
      <RouterView />
    </main>
  </div>
</template>
