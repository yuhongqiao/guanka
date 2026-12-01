<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'

const { t } = useI18n()
const route = useRoute()
</script>

<template>
  <section class="p-6">
    <h1 class="text-xl font-semibold">{{ t(String(route.meta.title ?? 'states.empty')) }}</h1>
    <p class="mt-3 text-neutral-500">{{ t('states.building') }}</p>
  </section>
</template>
