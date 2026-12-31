<script setup lang="ts">
import type { components } from '@/api/schema'
import { useI18n } from 'vue-i18n'
import ActorName from './ActorName.vue'
defineProps<{ item: components['schemas']['Requirement'] }>()
const { t } = useI18n()
</script>

<template>
  <div
    v-if="item.moduleName || item.raisedBy || item.registeredBy || item.dueOn"
    class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted [overflow-wrap:anywhere]"
  >
    <span
      v-if="item.moduleName"
      :title="t('bugs.module')"
      class="rounded bg-primary-soft px-1.5 py-0.5 text-primary"
      >{{ item.moduleName }}</span
    >
    <span v-if="item.raisedBy">{{ t('requirement.raisedBy') }} · {{ item.raisedBy }}</span>
    <span v-else-if="item.registeredBy"
      >{{ t('requirement.registered') }} ·
      <ActorName :kind="item.registeredKind" :name="item.registeredBy"
    /></span>
    <span v-if="item.dueOn">{{ t('requirement.dueOn') }} · {{ item.dueOn }}</span>
  </div>
</template>
