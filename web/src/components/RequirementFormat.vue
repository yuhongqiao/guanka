<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { prototypeURL } from '@/lib/prototype'
import Input from './ui/input.vue'

const prototype = defineModel<boolean>('prototype', { required: true })
const link = defineModel<string>('link', { required: true })
const { t } = useI18n()
const emit = defineEmits<{ edit: [] }>()
const url = computed(() => prototypeURL(link.value))
function choose(mode: boolean) {
  prototype.value = mode
  emit('edit')
}
</script>

<template>
  <div class="space-y-2">
    <div
      role="group"
      :aria-label="t('requirements.mode')"
      class="inline-flex gap-1 rounded-lg bg-canvas p-1"
    >
      <button
        v-for="mode in [false, true]"
        :key="String(mode)"
        type="button"
        :aria-pressed="prototype === mode"
        class="rounded-md px-3 py-1 text-sm font-medium text-muted hover:text-primary aria-pressed:bg-white aria-pressed:text-primary aria-pressed:shadow-sm"
        @click="choose(mode)"
      >
        {{ t(mode ? 'requirements.prototypeMode' : 'requirements.descriptionMode') }}
      </button>
    </div>
    <div v-if="prototype" class="space-y-1">
      <div class="flex items-center gap-2">
        <Input
          id="req-prototype"
          v-model="link"
          type="url"
          required
          :aria-label="t('requirements.prototypeMode')"
          :placeholder="t('requirements.prototypeHint')"
          :aria-invalid="!!link && !url"
          @input="emit('edit')"
        />
        <a
          v-if="url"
          :href="url"
          target="_blank"
          rel="noopener noreferrer"
          class="shrink-0 text-sm text-primary hover:underline"
          >{{ t('requirements.openPrototype') }} ↗</a
        >
      </div>
      <p v-if="link && !url" role="alert" class="text-xs text-danger">
        {{ t('requirements.invalidPrototype') }}
      </p>
    </div>
  </div>
</template>
