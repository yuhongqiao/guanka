<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Label from '@/components/ui/label.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { importReason, sheetCode } from '@/pages/tasks/importReason'

const props = defineProps<{
  open: boolean
  project: string
  version: string
  title: string
}>()
const emit = defineEmits<{ close: []; imported: [] }>()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const text = ref('')
const error = ref<unknown>(null)
const preview = ref<components['schemas']['TaskImport'] | null>(null)
const canCommit = computed(
  () =>
    (preview.value?.lines.length ?? 0) > 0 &&
    preview.value?.lines.every((line) => line.ok) === true,
)

watch(
  () => props.open,
  (open) => {
    if (open) return
    text.value = ''
    error.value = null
    preview.value = null
  },
)

async function readFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  text.value = await file.text()
}

async function run(commit: boolean) {
  error.value = null
  try {
    const result = await call(
      api.POST(
        commit
          ? '/api/projects/{project}/task-imports/commit'
          : '/api/projects/{project}/task-imports',
        {
          params: { path: { project: props.project } },
          body: { version: props.version, text: text.value },
        },
      ),
    )
    preview.value = result
    if (!commit) return
    succeeded(translate('tasks.imported'))
    emit('imported')
    emit('close')
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <Dialog :open="open" :title="title" @close="emit('close')">
    <form class="grid gap-3" @submit.prevent="run(false)">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <p v-if="version">{{ t('tasks.importInto', { version }) }}</p>
      <Label for="task-import">{{ t('tasks.columns') }}</Label>
      <p class="text-sm text-muted">{{ t('tasks.columnsPlan') }}</p>
      <Textarea id="task-import" v-model="text" rows="6" :placeholder="t('tasks.paste')" />
      <Label for="task-import-file">{{ t('tasks.paste') }}</Label>
      <input
        id="task-import-file"
        type="file"
        accept=".csv,text/csv,text/plain"
        @change="readFile"
      />
    </form>
    <p v-if="preview?.newLines?.length" class="mt-4 text-sm">
      {{ t('tasks.newLines', { names: preview.newLines.join('、') }) }}
    </p>
    <div v-if="preview" class="mt-4 overflow-x-auto" data-testid="import-preview">
      <table class="w-full text-left text-sm">
        <thead>
          <tr>
            <th>{{ t('tasks.name') }}</th>
            <th>WBS</th>
            <th>{{ t('tasks.lineName') }}</th>
            <th>{{ t('tasks.start') }}</th>
            <th>{{ t('tasks.preds') }}</th>
            <th>{{ t('tasks.result') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="line in preview.lines" :key="line.line">
            <td>{{ line.name }}</td>
            <td>
              {{ line.wbs || '—' }}
              <span v-if="sheetCode(line.wbsNote)" class="block text-xs text-muted">{{
                t('tasks.sheetWas', { code: sheetCode(line.wbsNote) })
              }}</span>
            </td>
            <td>{{ line.lineName || '—' }}</td>
            <td>{{ line.start || '—' }}</td>
            <td>{{ line.predecessors || '—' }}</td>
            <td>
              {{ line.ok ? t('tasks.importOk') : importReason(translate, line.reason || '') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <template #footer>
      <Button variant="ghost" type="button" @click="emit('close')">{{
        t('actions.cancel')
      }}</Button>
      <Button type="button" variant="ghost" @click="run(false)">{{ t('tasks.preview') }}</Button>
      <Button type="button" :disabled="!canCommit" @click="run(true)">{{
        t('tasks.confirm')
      }}</Button>
    </template>
  </Dialog>
</template>
