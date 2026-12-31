<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'
import Select from '@/components/ui/select.vue'

const props = defineProps<{
  id: string
  versions: components['schemas']['Version'][]
  mode?: 'move' | 'plan'
}>()
// null explicitly leaves the requirement unscheduled. An empty string still needs a choice.
const target = defineModel<string | null>({ required: true })
const { t } = useI18n()
const scheduled = computed({
  get: () => target.value !== null,
  set: (value: boolean) => {
    target.value = value ? (props.versions.length === 1 ? props.versions[0]!.code : '') : null
  },
})
const unavailable = computed(
  () => !!target.value && !props.versions.some((v) => v.code === target.value),
)
</script>

<template>
  <fieldset class="min-w-0 space-y-2 text-sm">
    <legend class="font-medium">{{ t('requirements.schedule') }}</legend>
    <div
      v-if="mode !== 'plan' && (versions.length || mode === 'move' || unavailable)"
      class="grid grid-cols-2 gap-1 rounded-lg border border-line bg-canvas p-1"
    >
      <label v-for="choice in [true, false]" :key="String(choice)" class="min-w-0">
        <input
          v-model="scheduled"
          type="radio"
          :name="id + '-schedule'"
          :value="choice"
          :disabled="choice && !versions.length"
          class="peer sr-only"
        />
        <span
          class="block cursor-pointer rounded-md px-1 py-1 text-center text-muted hover:text-ink peer-checked:bg-white peer-checked:font-medium peer-checked:text-primary peer-checked:shadow-sm peer-focus-visible:ring-2 peer-focus-visible:ring-primary peer-disabled:cursor-not-allowed peer-disabled:opacity-50"
          >{{
            choice
              ? t('requirements.scheduleNow')
              : mode === 'move'
                ? t('requirements.unschedule')
                : t('requirements.later')
          }}</span
        >
      </label>
    </div>
    <p v-if="unavailable" role="alert" class="text-xs text-danger">
      {{ t('requirements.unavailable', { version: target }) }}
    </p>
    <Select
      v-if="scheduled && versions.length"
      :id="id"
      :aria-label="t('requirements.version')"
      :model-value="unavailable ? '' : (target ?? '')"
      required
      @update:model-value="target = $event"
    >
      <option value="" disabled>{{ t('backlog.pickVersion') }}</option>
      <option v-for="item in versions" :key="item.id" :value="item.code">{{ item.code }}</option>
    </Select>
    <p v-else-if="!versions.length && scheduled" class="text-xs text-muted">
      {{ t('requirements.quickNoVersion') }}
    </p>
    <p v-else class="flex min-h-8 items-center text-xs leading-5 text-muted">
      {{
        mode === 'move'
          ? t('requirements.unscheduleHint')
          : versions.length
            ? t('requirements.laterHint')
            : t('requirements.noVersionHint')
      }}
    </p>
  </fieldset>
</template>
