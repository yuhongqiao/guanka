<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Label from '@/components/ui/label.vue'
import Textarea from '@/components/ui/textarea.vue'

const open = defineModel<boolean>('open', { required: true })
const reason = defineModel<string>('reason', { required: true })
withDefaults(defineProps<{ title: string; error?: string; action?: string }>(), {
  error: '',
  action: '',
})
const emit = defineEmits<{ confirm: [] }>()
const { t } = useI18n()
const local = ref('')

watch(open, (value) => {
  if (value) local.value = reason.value
})

function submit() {
  reason.value = local.value
  emit('confirm')
}
</script>

<template>
  <Dialog :open="open" :title="title" @close="open = false">
    <form id="reason-form" @submit.prevent="submit">
      <Label for="reason">{{ t('actions.reason') }}</Label>
      <Textarea id="reason" v-model="local" class="mt-1" rows="3" />
      <Alert v-if="error" class="mt-3">{{ error }}</Alert>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="open = false">{{ t('actions.cancel') }}</Button>
      <Button type="submit" form="reason-form">{{ action || t('actions.confirm') }}</Button>
    </template>
  </Dialog>
</template>
