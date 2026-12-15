<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import CommentBox from '@/components/CommentBox.vue'
import AsyncState from '@/components/AsyncState.vue'
import Alert from '@/components/ui/alert.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const {
  project,
  code,
  writable,
  inputId = 'bug-comment',
} = defineProps<{
  project: string
  code: string
  writable: boolean
  inputId?: string
}>()
const { t } = useI18n()
const client = useQueryClient()
const comment = defineModel<string>({ default: '' })
const error = ref<unknown>()
const busy = ref(false)
const target = `bug:${code}`
const path = { project }
const queryKey = ['projects', project, 'comments', 'bug', code]
const {
  data: comments,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey,
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/comments', { params: { path, query: { target } }, signal }),
    ),
})

async function sendComment() {
  if (busy.value || !writable) return
  busy.value = true
  error.value = null
  const body = comment.value
  try {
    await call(
      api.POST('/api/projects/{project}/comments', { params: { path }, body: { target, body } }),
    )
    if (comment.value === body) comment.value = ''
    succeeded(t('done.commented'))
    await Promise.all([
      client.invalidateQueries({ queryKey }),
      client.invalidateQueries({ queryKey: ['projects', project, 'bugs'] }),
      client.invalidateQueries({ queryKey: ['projects', project, 'activity'] }),
    ])
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="min-w-0 space-y-2">
    <h2 class="font-medium">
      {{ t('bug.comment') }}
    </h2>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <ul class="max-h-64 space-y-2 overflow-auto [overflow-wrap:anywhere]">
        <li
          v-for="item in comments?.items ?? []"
          :key="item.id"
          class="rounded-lg border border-line p-3"
        >
          <p class="text-sm font-medium">
            <ActorName :name="item.authorName" :kind="item.authorKind" :owner="item.ownerName" />
          </p>
          <p class="whitespace-pre-wrap text-sm leading-relaxed">{{ item.body }}</p>
        </li>
      </ul>
      <p
        v-if="comments && comments.items.length === 0"
        class="text-sm text-muted"
        data-testid="comments-empty"
      >
        {{ t('bug.noComments') }}
      </p>
    </AsyncState>
    <Alert v-if="error">{{ plainError(t, error) }}</Alert>
    <fieldset v-if="writable" :disabled="busy">
      <CommentBox
        v-model="comment"
        hide-label
        :label="t('bug.comment')"
        :input-id="inputId"
        testid="comment-body"
        @send="sendComment"
      />
    </fieldset>
  </section>
</template>
