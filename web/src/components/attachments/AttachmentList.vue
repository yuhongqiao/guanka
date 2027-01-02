<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { confirm } from '@/lib/confirm'
import { topOverlayOrder } from '@/lib/overlay-stack'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canAttach, projectWritable } from '@/lib/phases'
import { displayName, imageTypes, savedImages } from './bodyImages'
import AttachmentField from './AttachmentField.vue'
import AttachmentRow from './AttachmentRow.vue'
import { useAttachmentQueue } from './queue'

const props = withDefaults(
  defineProps<{
    project: string
    objectType: string
    objectId: string
    pasteEnabled?: boolean
    readOnly?: boolean
  }>(),
  { pasteEnabled: true },
)
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const error = ref<unknown>(null)
const busy = ref(false)
const section = ref<HTMLElement>()
const queue = useAttachmentQueue()

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', props.project]),
  enabled: computed(() => !props.readOnly),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: props.project } } })),
})
const canUpload = computed(
  () =>
    !props.readOnly &&
    projectWritable(projectInfo.value?.status) &&
    canAttach(projectInfo.value?.myRole),
)

const {
  data,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['attachments', props.project, props.objectType, props.objectId]),
  enabled: computed(() => props.objectId !== ''),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/attachments', {
        signal,
        params: {
          path: { project: props.project },
          query: { objectType: props.objectType, objectId: props.objectId },
        },
      }),
    ),
})

function href(id: string) {
  return `/api/projects/${props.project}/attachments/${id}`
}

const gallery = computed(() =>
  data.value?.items
    .filter((file) => imageTypes.includes(file.contentType))
    .map((file) => ({
      src: href(file.id),
      name: displayName(file.filename),
    })),
)

function refresh(project: string, objectType: string, objectId: string) {
  if (objectType === 'bug')
    void queryClient.invalidateQueries({ queryKey: ['projects', project, 'bugs'] })
  return queryClient.invalidateQueries({ queryKey: ['attachments', project, objectType, objectId] })
}

async function upload() {
  if (busy.value || !canUpload.value) return
  error.value = null
  busy.value = true
  const { project, objectType, objectId } = props
  const count = queue.files.length
  try {
    if (await queue.upload(project, objectType, objectId)) succeeded(translate('done.uploaded'))
    if (queue.files.length < count) {
      await refresh(project, objectType, objectId)
    }
  } finally {
    busy.value = false
  }
}

function paste(event: ClipboardEvent) {
  if (!canUpload.value || busy.value || queue.files.length) return
  const layer = section.value?.closest<HTMLElement>('[data-overlay]')
  if (Number(layer?.dataset.overlayOrder ?? 0) !== topOverlayOrder()) return
  if (queue.take(event)) void upload()
}

const imageUrls = computed(() => savedImages(props.project, data.value?.items))
defineExpose({ paste, imageUrls })
function onPaste(event: ClipboardEvent) {
  if (props.pasteEnabled) paste(event)
}
onMounted(() => window.addEventListener('paste', onPaste))
onUnmounted(() => window.removeEventListener('paste', onPaste))

async function remove(id: string, name: string) {
  const ok = await confirm({
    title: t('attachments.removeTitle'),
    body: t('attachments.removeBody', { name }),
    action: t('attachments.remove'),
    danger: true,
  })
  if (!ok) return
  busy.value = true
  error.value = null
  try {
    await call(
      api.DELETE('/api/projects/{project}/attachments/{attachmentId}', {
        params: { path: { project: props.project, attachmentId: id } },
      }),
    )
    succeeded(translate('done.deleted'))
    await refresh(props.project, props.objectType, props.objectId)
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section ref="section" class="min-w-0 space-y-3">
    <h2 class="font-medium">{{ t('attachments.title') }}</h2>
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <template v-if="canUpload">
      <AttachmentField
        :queue="queue"
        :disabled="busy"
        :locked="!!queue.files.length"
        instant
        @added="upload"
      />
      <Button
        v-if="queue.files.length && !busy"
        variant="ghost"
        data-testid="retry-files"
        @click="upload"
        >{{ t('attachments.retry') }}</Button
      >
    </template>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <p v-if="!data?.items.length && !queue.files.length" class="text-sm text-muted">
        {{ t('attachments.empty') }}
      </p>
      <ul v-if="data?.items.length" class="space-y-2">
        <AttachmentRow
          v-for="item in data.items"
          :key="item.id"
          :file="item"
          :href="href(item.id)"
          :gallery="gallery"
        >
          <button
            v-if="canUpload"
            type="button"
            class="shrink-0 px-2 py-1 text-sm text-muted hover:text-danger"
            :disabled="busy"
            @click="remove(item.id, item.filename)"
          >
            {{ t('attachments.remove') }}
          </button>
        </AttachmentRow>
      </ul>
    </AsyncState>
  </section>
</template>
