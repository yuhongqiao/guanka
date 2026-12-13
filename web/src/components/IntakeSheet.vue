<script setup lang="ts">
import { CircleCheck, Paperclip, X } from '@lucide/vue'
import { useQueryClient } from '@tanstack/vue-query'
import { nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { uploadAttachment } from '@/api/client'
import type { components } from '@/api/schema'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Sheet from '@/components/ui/sheet.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type RecordRef = Pick<components['schemas']['Requirement'], 'id' | 'code'>
const props = defineProps<{
  project: string
  kind: 'requirement' | 'bug'
  title: string
  ready: boolean
  create: () => Promise<RecordRef>
}>()
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{
  reset: [keepContext: boolean]
  created: [record: RecordRef]
  registered: [code: string]
}>()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const client = useQueryClient()
const form = ref<HTMLFormElement>()
const fileInput = ref<HTMLInputElement>()
const files = ref<File[]>([])
const saved = ref<RecordRef>()
const busy = ref(false)
const again = ref(false)
const edited = ref(false)
const restored = ref(false)
const error = ref<unknown>()

watch(open, (value) => {
  if (!value) return
  restored.value = edited.value
  if (!edited.value && !saved.value) emit('reset', false)
})

function markEdited() {
  edited.value = true
}

function clear(keepContext = false) {
  files.value = []
  saved.value = undefined
  error.value = null
  edited.value = restored.value = false
  emit('reset', keepContext)
  void nextTick(() => form.value?.querySelector('input')?.focus())
}

function close() {
  if (busy.value) return
  if (saved.value && !files.value.length) clear()
  again.value = false
  open.value = false
}

function stage(list?: FileList | null) {
  if (!list?.length || busy.value || saved.value) return
  edited.value = true
  files.value.push(...Array.from(list))
}

function selectFiles() {
  if (!fileInput.value) return
  stage(fileInput.value.files)
  fileInput.value.value = ''
}

function paste(event: ClipboardEvent) {
  if (!event.clipboardData?.files.length) return
  event.preventDefault()
  stage(event.clipboardData.files)
}

function removeFile(index: number) {
  files.value.splice(index, 1)
  if (saved.value && !files.value.length) finish(saved.value)
}

function finish(record: RecordRef) {
  error.value = null
  succeeded(props.kind === 'bug' ? t('actions.saved') : t('done.registered', { code: record.code }))
  if (again.value) clear(true)
  else if (props.kind === 'requirement') {
    clear()
    open.value = false
    emit('registered', record.code)
  }
}

async function submit() {
  if (busy.value || (saved.value ? !files.value.length : !props.ready)) return
  busy.value = true
  error.value = null
  try {
    // A retry owns the original id, never a second POST of the report.
    if (!saved.value) {
      saved.value = await props.create()
      emit('created', saved.value)
      const affected =
        props.kind === 'bug'
          ? ['bugs', 'board', 'activity']
          : ['requirements', 'backlog', 'board', 'activity']
      void client.invalidateQueries({
        queryKey: ['projects', props.project],
        predicate: (query) => affected.includes(String(query.queryKey[2])),
      })
    }
    while (files.value[0]) {
      await uploadAttachment(props.project, props.kind, saved.value.id, files.value[0])
      files.value.shift()
    }
    finish(saved.value)
  } catch (err) {
    error.value = err
    await nextTick()
    form.value?.querySelector('[role="alert"]')?.scrollIntoView?.({ block: 'nearest' })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Sheet :open="open" :title="title" @close="close">
    <form
      id="intake-form"
      ref="form"
      class="space-y-4"
      @submit.prevent="submit"
      @paste="paste"
      @input="markEdited"
      @change="markEdited"
    >
      <template v-if="!saved">
        <div
          v-if="restored"
          class="flex items-center justify-between rounded-md bg-canvas px-3 py-2 text-sm text-muted"
        >
          {{ t('actions.draftHere') }}
          <button type="button" class="text-primary" :disabled="busy" @click="clear()">
            {{ t('actions.clearDraft') }}
          </button>
        </div>
        <fieldset class="min-w-0 space-y-4" :disabled="busy">
          <slot :error="error" :mark-edited="markEdited" />
          <div
            class="flex flex-wrap items-center gap-2 rounded-md border border-dashed border-line px-3 py-2 text-sm"
          >
            <button
              type="button"
              class="inline-flex items-center gap-1 text-primary"
              @click="fileInput?.click()"
            >
              <Paperclip :size="16" aria-hidden="true" />{{ t('attachments.addFiles') }}
            </button>
            <span class="text-xs text-muted">{{ t('attachments.pasteFiles') }}</span>
            <input ref="fileInput" type="file" hidden multiple @change="selectFiles" />
          </div>
        </fieldset>
      </template>
      <p v-else-if="files.length && !busy" role="status" class="text-sm text-ink">
        {{ t('attachments.pending', { code: saved.code, count: files.length }) }}
      </p>
      <ul v-if="files.length" class="space-y-1 text-sm">
        <li
          v-for="(file, index) in files"
          :key="index"
          class="flex items-center gap-2 rounded-md bg-canvas px-3 py-1"
        >
          <span class="flex-1 truncate" :title="file.name">{{ file.name }}</span>
          <button
            type="button"
            class="p-1 text-muted"
            data-testid="unstage-file"
            :disabled="busy"
            :aria-label="t('attachments.unstage', { name: file.name })"
            @click="removeFile(index)"
          >
            <X :size="16" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    </form>
    <div v-if="saved && !files.length && kind === 'bug'" class="space-y-4">
      <p class="flex items-start gap-2 text-sm" role="status">
        <CircleCheck class="text-success" :size="18" aria-hidden="true" />{{ t('bugs.saved') }}
      </p>
      <RouterLink
        class="inline-block text-sm text-primary hover:underline"
        :to="`/projects/${project}/bugs/${saved.code}`"
        >{{ saved.code }} {{ t('bugs.openDetail') }}</RouterLink
      >
      <AttachmentList :project="project" object-type="bug" :object-id="saved.id" />
    </div>
    <template #footer>
      <label v-if="!saved" class="mr-auto flex items-center gap-1.5 text-sm text-muted">
        <input id="intake-again" v-model="again" :disabled="busy" type="checkbox" />{{
          t('actions.keepGoing')
        }}
      </label>
      <Button variant="ghost" :disabled="busy" @click="close">{{ t('actions.close') }}</Button>
      <Button
        v-if="!saved"
        type="submit"
        form="intake-form"
        :data-testid="kind === 'bug' ? 'bug-save' : 'req-save'"
        :pending="busy"
        :disabled="!ready"
        >{{ title }}</Button
      >
      <Button
        v-else-if="files.length"
        type="submit"
        form="intake-form"
        data-testid="retry-files"
        :pending="busy"
        >{{ busy ? t('attachments.upload') : t('attachments.retry') }}</Button
      >
      <Button v-else-if="kind === 'bug'" @click="clear(true)">{{ t('bugs.another') }}</Button>
    </template>
  </Sheet>
</template>
