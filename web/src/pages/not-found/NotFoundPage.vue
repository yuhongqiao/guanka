<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <section class="mx-auto max-w-3xl p-6">
    <h1 class="text-2xl font-semibold">{{ t('not-found.title') }}</h1>
    <p class="mt-4">
      <RouterLink to="/" class="underline">{{ t('not-found.home') }}</RouterLink>
    </p>
  </section>
</template>
