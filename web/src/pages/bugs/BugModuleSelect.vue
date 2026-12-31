<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Select from '@/components/ui/select.vue'
import { useBugModules } from './bug-modules'

const props = defineProps<{ project: string }>()
const value = defineModel<string>({ required: true })
const { t } = useI18n()
const { data, error, refetch } = useBugModules(() => props.project)
</script>
<template>
  <button v-if="error" type="button" class="text-sm text-danger" @click="refetch()">
    {{ t('bugs.retryModules') }}
  </button>
  <label v-else-if="data?.items.length || value" class="min-w-0 space-y-1">
    <span class="font-medium">{{ t('bugs.module') }}</span>
    <Select
      v-model="value"
      :aria-label="t('bugs.module')"
      data-testid="bug-module"
      class="max-w-full"
      :disabled="!data"
    >
      <option value="">{{ t('bugs.unclassified') }}</option>
      <option
        v-if="value && !data?.items.some((item) => item.id === value)"
        :value="value"
        disabled
      >
        {{ data ? t('bugs.moduleMissing') : t('states.loading') }}
      </option>
      <option v-for="item in data?.items" :key="item.id" :value="item.id">{{ item.name }}</option>
    </Select>
  </label>
</template>
