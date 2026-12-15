<script setup lang="ts">
import { ImagePlus, X } from '@lucide/vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError } from '@/api/client'
import Alert from '@/components/ui/alert.vue'
import { plainError } from '@/lib/errors'
import { imageTypes } from './bodyImages'
import AttachmentRow from './AttachmentRow.vue'
import type { AttachmentQueue } from './queue'

const props = defineProps<{
  queue: AttachmentQueue
  disabled?: boolean
  locked?: boolean
  instant?: boolean
}>()
const emit = defineEmits<{ added: []; removed: [] }>()
const { t } = useI18n()
const input = ref<HTMLInputElement>()
const dragging = ref(false)
const busy = computed(() => props.disabled || !!props.queue.total)
const message = computed(() => {
  const err = props.queue.error
  if (err instanceof ApiError && err.status === 413) return t('attachments.tooLarge')
  return plainError((key, args) => t(key, args ?? {}), err)
})

function select(list?: FileList | null) {
  dragging.value = false
  if (busy.value || !list?.[0]) return
  if (props.locked && props.queue.files[0]?.key && !imageTypes.includes(list[0].type)) return
  if (props.locked) props.queue.replaceFailed(list[0])
  else props.queue.add(list)
  if (input.value) input.value.value = ''
  if (!props.locked) emit('added')
}

function choose() {
  input.value?.click()
}

function remove(index: number) {
  props.queue.remove(index)
  emit('removed')
}

function show() {
  if (!props.queue.files.length) choose()
  else input.value?.parentElement?.scrollIntoView?.({ block: 'nearest' })
}

defineExpose({ show })
</script>

<template>
  <div class="min-w-0 space-y-2" data-testid="attachment-field">
    <button
      v-if="!locked"
      type="button"
      class="attachment-drop flex w-full items-center gap-3 rounded-lg border border-dashed px-3 py-3 text-left text-sm hover:border-primary hover:bg-primary-soft disabled:opacity-50"
      :class="dragging ? 'border-primary bg-primary-soft' : 'border-faint'"
      :disabled="busy"
      data-testid="attachment-upload"
      @click="choose"
      @dragover.prevent="dragging = true"
      @dragleave="dragging = false"
      @drop.prevent.stop="select($event.dataTransfer?.files)"
    >
      <span
        class="pointer-events-none grid size-10 shrink-0 place-items-center rounded-lg bg-primary-soft text-primary"
        ><ImagePlus :size="20" aria-hidden="true"
      /></span>
      <span class="pointer-events-none min-w-0">
        <span class="block font-medium text-primary">{{
          instant ? t('attachments.uploadFiles') : t('attachments.addFiles')
        }}</span>
        <span class="block text-xs text-muted">{{
          instant ? t('attachments.paste') : t('attachments.pasteFiles')
        }}</span>
      </span>
    </button>
    <input
      v-if="!locked || queue.error"
      ref="input"
      type="file"
      :multiple="!locked"
      :accept="queue.files[0]?.key ? imageTypes.join(',') : undefined"
      hidden
      :disabled="busy"
      @change="select(input?.files)"
    />
    <p v-if="queue.total && queue.files.length" class="text-sm text-primary" role="status">
      {{
        t('attachments.progress', {
          current: queue.total - queue.files.length + 1,
          total: queue.total,
        })
      }}
    </p>
    <Alert v-if="queue.error && queue.files[0]" class="wrap-anywhere">
      {{ t('attachments.failed', { name: queue.files[0].file.name, reason: message }) }}
      <button type="button" class="ml-2 text-primary underline" :disabled="busy" @click="choose">
        {{ t('attachments.replace') }}
      </button>
    </Alert>
    <ul v-if="queue.files.length" class="space-y-2">
      <AttachmentRow v-for="({ id, file, key }, index) in queue.files" :key="id" :file="file">
        <button
          v-if="!key"
          type="button"
          class="icon-close hover:text-danger"
          data-testid="unstage-file"
          :disabled="busy"
          :aria-label="t('attachments.unstage', { name: file.name })"
          @click="remove(index)"
        >
          <X :size="16" aria-hidden="true" />
        </button>
      </AttachmentRow>
    </ul>
  </div>
</template>
