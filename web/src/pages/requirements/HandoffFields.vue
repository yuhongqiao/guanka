<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Input from '@/components/ui/input.vue'
import Textarea from '@/components/ui/textarea.vue'
import TeamFields from './TeamFields.vue'
import type { Member, Team } from './team'
defineProps<{ people: Member[]; batch?: boolean; action: string }>()
const team = defineModel<Team>('team', { required: true })
const note = defineModel<string>('note', { required: true })
const environment = defineModel<string>('environment', { required: true })
const { t } = useI18n()
</script>

<template>
  <div v-if="action === 'submit' || action === 'assign'" class="grid grid-cols-3 gap-2">
    <TeamFields v-model="team" :batch="batch" :people="people" />
  </div>
  <label v-if="action === 'submit'" class="block">
    {{ t('requirements.environment') }}
    <Input
      v-model="environment"
      class="mt-1"
      maxlength="100"
      :placeholder="batch ? t('requirements.keepTeam') : undefined"
    />
  </label>
  <label v-if="action !== 'assign'" class="block">
    {{ t(action === 'return' ? 'requirements.returnNote' : 'requirements.handoffNote') }}
    <Textarea
      v-model="note"
      class="mt-1"
      rows="2"
      maxlength="500"
      :required="action === 'return'"
    />
  </label>
</template>
