<script setup lang="ts">
import { Bug, FileText, CircleCheck, Paperclip } from '@lucide/vue'
import { useQueryClient } from '@tanstack/vue-query'
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'
import AttachmentField from '@/components/attachments/AttachmentField.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import { allowFileDrop, useAttachmentQueue } from '@/components/attachments/queue'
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
  body?: string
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
const projectName = computed(
  () =>
    (open.value &&
      client.getQueryData<{ name: string }>(['projects', props.project, 'project'])?.name) ||
    props.project,
)
const form = ref<HTMLFormElement>()
const picker = ref<InstanceType<typeof AttachmentField>>()
const queue = useAttachmentQueue()
const saved = ref<RecordRef>()
const busy = ref(false)
const again = ref(false)
const edited = ref(false)
const restored = ref(false)
const error = ref<unknown>()

watch(
  open,
  (value) => {
    if (!value) return
    restored.value = edited.value
    if (!edited.value && !saved.value) emit('reset', false)
  },
  { immediate: true },
)

function markEdited() {
  edited.value = true
}

function clear(keepContext = false) {
  queue.clear()
  saved.value = undefined
  error.value = null
  edited.value = restored.value = false
  emit('reset', keepContext)
  void nextTick(() => form.value?.querySelector('input')?.focus())
}

function close() {
  if (busy.value) return
  if (saved.value && !queue.files.length) clear()
  again.value = false
  open.value = false
}

function takeFiles(event: DragEvent | ClipboardEvent) {
  if (busy.value || saved.value) return
  if (queue.take(event)) markEdited()
}

function removed() {
  if (saved.value && !queue.files.length) finish(saved.value)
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
  if (busy.value || (saved.value ? !queue.files.length : !props.ready)) return
  busy.value = true
  error.value = null
  try {
    // A retry owns the original id, never a second POST of the report.
    if (!saved.value) {
      saved.value = await props.create()
      if (props.body) queue.prepareImages(props.body)
      emit('created', saved.value)
    }
    const complete = await queue.upload(props.project, props.kind, saved.value.id)
    const affected =
      props.kind === 'bug'
        ? ['bugs', 'board', 'activity', 'cases', 'test-runs']
        : ['requirements', 'requirement', 'backlog', 'board', 'activity', 'cases', 'test-runs']
    void client.invalidateQueries({
      queryKey: ['projects', props.project],
      predicate: (query) =>
        affected.includes(String(query.queryKey[2])) ||
        (query.queryKey[2] === 'requirements' && query.queryKey[3] === 'list'),
    })
    if (complete) finish(saved.value)
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
    if (error.value || queue.error) {
      await nextTick()
      form.value?.querySelector('[role="alert"]')?.scrollIntoView?.({ block: 'nearest' })
    }
  }
}
</script>

<template>
  <Sheet v-if="open" :open="open" :title="title" editor @close="close">
    <template #icon>
      <Bug v-if="kind === 'bug'" class="shrink-0 text-danger" :size="19" aria-hidden="true" />
      <FileText v-else class="shrink-0 text-primary" :size="19" aria-hidden="true" />
    </template>
    <template #context>
      <span class="truncate border-l pl-3 text-sm text-muted" :title="projectName">{{
        projectName
      }}</span>
    </template>
    <form
      id="intake-form"
      ref="form"
      class="intake-form"
      :class="{ 'intake-done': saved, 'requirement-form': kind === 'requirement' && !saved }"
      @submit.prevent="submit"
      @paste="takeFiles"
      @dragover="allowFileDrop"
      @drop="takeFiles"
      @input="markEdited"
      @change="markEdited"
    >
      <div class="intake-content">
        <div
          v-if="!saved && restored"
          class="flex items-center justify-between rounded-md bg-canvas px-3 py-2 text-sm text-muted"
        >
          {{ t('actions.draftHere') }}
          <button type="button" class="text-primary" :disabled="busy" @click="clear()">
            {{ t('actions.clearDraft') }}
          </button>
        </div>
        <fieldset v-if="!saved" class="min-w-0 space-y-4" :disabled="busy">
          <slot :error="error" :mark-edited="markEdited" :images="queue.images" :busy="busy" />
        </fieldset>
        <p v-else-if="queue.files.length && !busy" role="status" class="text-sm text-ink">
          {{ t('attachments.pending', { code: saved.code, count: queue.files.length }) }}
        </p>
        <AttachmentField
          v-if="saved ? queue.files.length : kind === 'bug'"
          ref="picker"
          :queue="queue"
          :locked="!!saved"
          :disabled="busy"
          @added="markEdited"
          @removed="removed"
        />
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </div>
      <fieldset v-if="!saved" class="intake-properties" :disabled="busy">
        <slot name="properties" :error="error" />
        <AttachmentField
          v-if="kind === 'requirement'"
          ref="picker"
          :queue="queue"
          :disabled="busy"
          @added="markEdited"
        />
      </fieldset>
    </form>
    <div v-if="saved && !queue.files.length && kind === 'bug'" class="intake-success">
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
      <button
        v-if="!saved"
        type="button"
        class="inline-flex min-h-10 shrink-0 items-center gap-1 rounded-md px-2 text-sm text-primary hover:bg-primary-soft"
        :disabled="busy"
        :aria-label="
          queue.files.length
            ? t('attachments.showFiles', { count: queue.files.length })
            : t('attachments.addFiles')
        "
        @click="picker?.show()"
      >
        <Paperclip :size="16" aria-hidden="true" />
        <span v-if="queue.files.length" role="status">{{ queue.files.length }}</span>
      </button>
      <label
        v-if="!saved"
        class="mr-auto flex cursor-pointer items-center gap-2 text-sm text-muted"
      >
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
        v-else-if="queue.files.length"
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
