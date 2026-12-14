<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'
import Label from '@/components/ui/label.vue'
import Textarea from '@/components/ui/textarea.vue'

const model = defineModel<string>({ default: '' })

defineProps<{
  label: string
  inputId: string
  testid?: string
  hideLabel?: boolean
}>()

const emit = defineEmits<{ send: [] }>()
const { t } = useI18n()
const empty = computed(() => model.value.trim() === '')

function onEnter(event: KeyboardEvent) {
  if (event.isComposing || event.repeat || !(event.ctrlKey || event.metaKey)) return
  event.preventDefault()
  submit()
}

function submit() {
  if (model.value.trim() === '') return
  emit('send')
}
</script>

<template>
  <form class="flex flex-col items-start gap-2" @submit.prevent="submit">
    <Label :for="inputId" :class="hideLabel ? 'sr-only' : ''">{{ label }}</Label>
    <Textarea
      :id="inputId"
      v-model="model"
      rows="3"
      class="self-stretch"
      :data-testid="testid"
      @keydown.enter="onEnter"
    />
    <Button type="submit" :disabled="empty" aria-keyshortcuts="Control+Enter Meta+Enter">{{
      t('actions.send')
    }}</Button>
  </form>
</template>
