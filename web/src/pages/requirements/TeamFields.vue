<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Select from '@/components/ui/select.vue'
import { candidates, labels, slots, type Member, type Team } from './team'
defineProps<{ people: Member[]; batch?: boolean; only?: keyof Team }>()
const team = defineModel<Team>({ required: true })
const { t } = useI18n()
</script>

<template>
  <label v-for="slot in only ? [only] : slots" :key="slot" class="block min-w-0 text-sm">
    {{ t(labels[slot]) }}
    <Select
      class="mt-1"
      :name="slot"
      :model-value="team[slot] ?? (batch ? 'keep' : '')"
      @update:model-value="team = { ...team, [slot]: $event === 'keep' ? undefined : $event }"
    >
      <option v-if="batch" value="keep">{{ t('requirements.keepTeam') }}</option>
      <option value="">{{ t('requirement.unassigned') }}</option>
      <option v-for="m in candidates(people, slot)" :key="m.id" :value="m.userId">
        {{ m.name }} · {{ t(`role.${m.role}`) }}
      </option>
    </Select>
  </label>
</template>
