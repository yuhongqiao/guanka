<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type RequirementEditor from './RequirementEditor.vue'
import Textarea from './ui/textarea.vue'

defineProps<{
  images: Map<string, File>
  saved?: Map<string, string>
  placeholder: string
  disabled: boolean
}>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
const editor = shallowRef<typeof RequirementEditor>()
const plain = ref(false)
const failed = ref(false)

// Don't replace a focused textarea mid-keystroke or during IME composition.
import('./RequirementEditor.vue').then(
  (module) => {
    editor.value = module.default
  },
  () => {
    failed.value = true
  },
)
</script>

<template>
  <component
    :is="editor"
    v-if="editor && !plain"
    v-model="model"
    :images="images"
    :saved="saved"
    :placeholder="placeholder"
    :disabled="disabled"
  />
  <div v-else class="overflow-hidden rounded-lg border bg-white focus-within:border-primary">
    <div class="flex h-10 items-center justify-between border-b bg-canvas px-3 text-sm text-muted">
      <span role="status">{{
        t(
          failed
            ? 'requirements.plainFallback'
            : editor
              ? 'requirements.markdown'
              : 'requirements.loadingEditor',
        )
      }}</span>
      <button v-if="editor" type="button" class="text-primary" @click="plain = false">
        {{ t('requirements.useRich') }}
      </button>
    </div>
    <Textarea
      id="req-body"
      v-model="model"
      class="border-0"
      :aria-label="t('requirement.body')"
      :placeholder="placeholder"
      :disabled="disabled"
      @focus="plain = true"
    />
  </div>
</template>
