<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'
import { useBugModules } from '@/pages/bugs/bug-modules'
import Label from './ui/label.vue'
import Input from './ui/input.vue'
import Select from './ui/select.vue'

const props = defineProps<{ project: string; humans: components['schemas']['Member'][] }>()
const moduleId = defineModel<string>('moduleId', { required: true })
const dueOn = defineModel<string>('dueOn', { required: true })
const source = defineModel<string>('source', { required: true })
const raisedBy = defineModel<string>('raisedBy', { required: true })
const { t } = useI18n()
const { data: modules, error, refetch } = useBugModules(() => props.project)
const sources = [
  'internal',
  'customer',
  'testing',
  'wechat',
  'meeting',
  'chat',
  'email',
  'verbal',
  'contract',
  'import',
  'other',
]
</script>

<template>
  <div class="grid grid-cols-2 gap-3">
    <div class="min-w-0 space-y-1">
      <Label for="req-module">{{ t('bugs.module') }}</Label>
      <Select id="req-module" v-model="moduleId" :disabled="!modules">
        <option value="">{{ t('bugs.unclassified') }}</option>
        <option v-for="item in modules?.items" :key="item.id" :value="item.id">
          {{ item.name }}
        </option>
      </Select>
      <button v-if="error" type="button" class="text-xs text-danger" @click="refetch()">
        {{ t('actions.retry') }}
      </button>
    </div>
    <div class="min-w-0 space-y-1">
      <Label for="req-due">{{ t('requirement.dueOn') }}</Label>
      <Input id="req-due" v-model="dueOn" type="date" class="min-w-0" />
    </div>
    <div class="space-y-1">
      <Label for="req-source">{{ t('requirement.source') }}</Label>
      <Select id="req-source" v-model="source">
        <option value="">{{ t('requirement.sourceNone') }}</option>
        <option v-for="value in sources" :key="value" :value="value">
          {{ t(`requirement.source${value[0]?.toUpperCase()}${value.slice(1)}`) }}
        </option>
      </Select>
    </div>
    <div class="space-y-1">
      <Label for="req-raised">{{ t('requirement.raisedBy') }}</Label>
      <Input
        id="req-raised"
        v-model="raisedBy"
        list="req-people"
        autocomplete="off"
        :placeholder="t('requirements.raisedHint')"
      />
      <datalist id="req-people">
        <option v-for="member in humans" :key="member.id" :value="member.name" />
      </datalist>
    </div>
  </div>
</template>
