<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'

const { t } = useI18n()
</script>

<template>
  <WorkbenchPage :title="t('my.title')">
    <p class="empty-next">{{ t('my.empty') }}</p>
    <template #aside>
      <p class="text-sm text-muted">{{ t('my.empty') }}</p>
    </template>
  </WorkbenchPage>
</template>
