<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'

defineProps<{ project: string; retest?: components['schemas']['Retest'] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="retest" class="flex flex-wrap gap-1 text-xs" :aria-label="t('cases.reason')">
    <RouterLink
      v-if="retest.change"
      class="pill whitespace-nowrap hover:underline"
      data-tone="blocked"
      :to="{ name: 'requirement', params: { project, req: retest.change } }"
    >
      {{ t('cases.change') }} · {{ retest.change }}
    </RouterLink>
    <template v-for="kind in ['regression', 'waiting'] as const" :key="kind">
      <RouterLink
        v-for="code in retest[kind]"
        :key="code"
        class="pill whitespace-nowrap hover:underline"
        :data-tone="kind === 'waiting' ? 'fail' : 'blocked'"
        :to="{ name: 'bug', params: { project, bugId: code } }"
      >
        {{ t(kind === 'waiting' ? 'cases.waiting' : 'cases.regression') }} · {{ code }}
      </RouterLink>
    </template>
  </div>
</template>
