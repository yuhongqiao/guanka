<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, api, call } from '@/api/client'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canAttach, projectWritable } from '@/lib/phases'

const props = defineProps<{ project: string; objectType: string; objectId: string }>()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const error = ref<unknown>(null)
const busy = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', props.project]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: props.project } } })),
})
const canUpload = computed(
  () => projectWritable(projectInfo.value?.status) && canAttach(projectInfo.value?.myRole),
)

const { data } = useQuery({
  queryKey: computed(() => ['attachments', props.project, props.objectType, props.objectId]),
  enabled: computed(() => props.objectId !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/attachments', {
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

async function upload(file: File) {
  error.value = null
  busy.value = true
  const body = new FormData()
  body.set('objectType', props.objectType)
  body.set('objectId', props.objectId)
  body.set('file', file)
  try {
    const response = await fetch(`/api/projects/${props.project}/attachments`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'X-Guanka-Upload': '1' },
      body,
    })
    if (!response.ok) {
      const payload = (await response.json().catch(() => null)) as {
        error?: { code?: string; message?: string }
      } | null
      throw new ApiError(
        response.status,
        payload?.error?.code ?? 'UNKNOWN',
        payload?.error?.message ?? response.statusText,
      )
    }
    succeeded(translate('done.uploaded'))
    await queryClient.invalidateQueries({
      queryKey: ['attachments', props.project, props.objectType, props.objectId],
    })
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}

function onFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) void upload(file)
}

function onPaste(event: ClipboardEvent) {
  const file = event.clipboardData?.files?.[0]
  if (!file || !canUpload.value) return
  event.preventDefault()
  void upload(file)
}

onMounted(() => window.addEventListener('paste', onPaste))
onUnmounted(() => window.removeEventListener('paste', onPaste))

async function remove(id: string) {
  error.value = null
  try {
    await call(
      api.DELETE('/api/projects/{project}/attachments/{attachmentId}', {
        params: { path: { project: props.project, attachmentId: id } },
      }),
    )
    succeeded(translate('done.deleted'))
    await queryClient.invalidateQueries({
      queryKey: ['attachments', props.project, props.objectType, props.objectId],
    })
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <section class="space-y-2">
    <h2 class="font-medium">{{ t('attachments.title') }}</h2>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <p v-if="(data?.items.length ?? 0) === 0" class="text-sm text-neutral-500">
      {{ t('attachments.empty') }}
    </p>
    <ul class="space-y-2">
      <li
        v-for="item in data?.items ?? []"
        :key="item.id"
        class="rounded border bg-white p-2 text-sm"
      >
        <a
          v-if="item.contentType.startsWith('image/')"
          data-testid="attachment-image"
          :href="href(item.id)"
          target="_blank"
          rel="noopener"
        >
          <img :src="href(item.id)" :alt="item.filename" class="max-h-48 rounded" />
        </a>
        <a v-else class="underline" :href="href(item.id)">{{ item.filename }}</a>
        <p>{{ item.filename }}</p>
        <p class="text-neutral-500">{{ item.uploaderName }}</p>
        <p class="text-neutral-500">
          {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
        </p>
        <Button v-if="canUpload" variant="ghost" :disabled="busy" @click="remove(item.id)">{{
          t('attachments.remove')
        }}</Button>
      </li>
    </ul>
    <div v-if="canUpload" class="flex flex-wrap items-center gap-3 text-sm">
      <Button
        type="button"
        variant="ghost"
        data-testid="attachment-upload"
        :disabled="busy"
        @click="fileInput?.click()"
      >
        {{ t('attachments.upload') }}
      </Button>
      <input
        ref="fileInput"
        class="sr-only"
        type="file"
        tabindex="-1"
        :disabled="busy"
        @change="onFile"
      />
      <span class="text-neutral-500">{{ t('attachments.paste') }}</span>
    </div>
  </section>
</template>
