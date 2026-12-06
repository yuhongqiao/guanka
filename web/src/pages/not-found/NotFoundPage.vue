<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '@/components/EmptyState.vue'

const { t } = useI18n()
</script>

<template>
  <EmptyState>
    <p class="text-base font-medium">{{ t('not-found.title') }}</p>
    <RouterLink class="go-person" to="/my">{{ t('not-found.home') }}</RouterLink>
  </EmptyState>
</template>
