<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import Dialog from '@/components/ui/dialog.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Select from '@/components/ui/select.vue'
import Input from '@/components/ui/input.vue'
import Textarea from '@/components/ui/textarea.vue'
import AsyncState from '@/components/AsyncState.vue'
import { showDateTime } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{
  project: string
  items: components['schemas']['Bug'][]
  history: boolean
  environment?: string
  versions?: components['schemas']['Version'][]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const client = useQueryClient()
// Pin the reviewed ids and row versions until the dialog closes.
const { project, items, history } = props
const first = items[0]!
const path = { project }
const storageKey = 'bug-release:' + project + ':' + client.getQueryData<{ id: string }>(['me'])?.id
const environment = ref(props.environment || '')
if (!history && !environment.value) {
  try {
    environment.value = localStorage.getItem(storageKey) || ''
  } catch {
    // Storage may be disabled.
  }
}
const result = ref('success')
const note = ref('')
const commit = ref('')
const deployedAt = ref('')
const version = ref(
  items.every((b) => b.fixedVersion === first.fixedVersion) ? first.fixedVersion || '' : '',
)
const saving = ref(false)
const error = ref<unknown>()
const environments = useQuery({
  queryKey: ['projects', project, 'environments'],
  queryFn: ({ signal }) =>
    call(api.GET('/api/projects/{project}/environments', { params: { path }, signal })),
  enabled: !history,
})
const detail = useQuery({
  queryKey: ['projects', project, 'bug', first.code],
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project, bug: first.code } },
        signal,
      }),
    ),
  enabled: history,
})
const options = computed(() => environments.data.value?.items ?? [])
const envID = computed(
  () =>
    options.value.find((e) => e.id === environment.value)?.id ??
    (options.value.length === 1 ? options.value[0]!.id : ''),
)
const records = computed(() => detail.data.value?.releaseHistory ?? [])
const problem = computed(() => {
  if (items.length > 100) return t('bugs.releaseLimit')
  if (
    result.value === 'rolled_back' &&
    envID.value &&
    !items.every((b) => b.releaseEnvironments?.some((e) => e.id === envID.value))
  )
    return t('bugs.rollbackWarning')
  return ''
})
async function submit() {
  if (saving.value || !envID.value || problem.value) return
  saving.value = true
  error.value = undefined
  const environmentId = envID.value
  try {
    await call(
      api.POST('/api/projects/{project}/deployments', {
        params: { path },
        body: {
          environmentId,
          version: version.value,
          commit: commit.value.trim(),
          result: result.value,
          note: note.value.trim(),
          deployedAt: deployedAt.value || undefined,
          bugs: items.map(({ code, rowVersion }) => ({ code, rowVersion })),
        },
      }),
    )
    try {
      localStorage.setItem(storageKey, environmentId)
    } catch {
      // Remembering the environment is optional.
    }
    succeeded(t('bugs.releaseSaved', { count: items.length }))
    emit('saved')
    emit('close')
    void client.invalidateQueries({ queryKey: ['my'] })
    await client.invalidateQueries({ queryKey: ['projects', project] })
  } catch (err) {
    error.value = err
    if (err instanceof ApiError && err.code === 'CONFLICT')
      await client.invalidateQueries({ queryKey: ['projects', project] })
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Teleport to="body">
    <Dialog
      open
      :title="history ? t('bugs.releaseHistory') : t('bugs.recordRelease')"
      @close="!saving && emit('close')"
    >
      <div class="space-y-3 text-sm">
        <p class="font-medium [overflow-wrap:anywhere]">
          {{
            items.length === 1
              ? first.code + ' · ' + first.title
              : t('bugs.selected', { count: items.length })
          }}
        </p>
        <AsyncState
          v-if="history"
          :pending="detail.isPending.value"
          :error="detail.error.value"
          @retry="detail.refetch()"
        >
          <p v-if="!records.length" class="text-muted">{{ t('bugs.noReleases') }}</p>
          <ol class="divide-y divide-line">
            <li
              v-for="row in records"
              :key="row.id"
              class="space-y-1 py-3 [overflow-wrap:anywhere]"
            >
              <div class="flex justify-between gap-2">
                <strong>{{ row.environment }}</strong>
                <span
                  class="shrink-0"
                  :class="row.result === 'success' ? 'text-success' : 'text-danger'"
                  >{{ t(`environments.results.${row.result}`) }}</span
                >
              </div>
              <div class="text-xs text-muted">
                {{
                  [showDateTime(row.deployedAt), row.actorName, row.version, row.commit]
                    .filter(Boolean)
                    .join(' · ')
                }}
              </div>
              <p v-if="row.note" class="whitespace-pre-wrap">{{ row.note }}</p>
            </li>
          </ol>
        </AsyncState>
        <AsyncState
          v-else
          :pending="environments.isPending.value"
          :error="environments.error.value"
          @retry="environments.refetch()"
        >
          <RouterLink
            v-if="!options.length"
            class="text-primary"
            :to="{ name: 'environments', params: { project } }"
            >{{ t('bugs.setupEnvironment') }}</RouterLink
          >
          <form v-else id="bug-release" class="grid grid-cols-2 gap-3" @submit.prevent="submit">
            <label class="min-w-0"
              >{{ t('bugs.environmentFilter') }}
              <Select
                class="mt-1"
                name="releaseEnvironment"
                :model-value="envID"
                @update:model-value="environment = $event"
              >
                <option value="" disabled>{{ t('bugs.pickEnvironment') }}</option>
                <option v-for="e in options" :key="e.id" :value="e.id">{{ e.name }}</option>
              </Select>
            </label>
            <label
              >{{ t('environments.result') }}
              <Select v-model="result" name="releaseResult" class="mt-1">
                <option v-for="r in ['success', 'failed', 'rolled_back']" :key="r" :value="r">
                  {{ t(`environments.results.${r}`) }}
                </option>
              </Select>
            </label>
            <label
              >{{ t('environments.version') }}
              <Select v-model="version" name="releaseVersion" class="mt-1">
                <option value="">{{ t('states.none') }}</option>
                <option v-for="v in versions" :key="v.id" :value="v.code">{{ v.code }}</option>
              </Select>
            </label>
            <label
              >{{ t('environments.commit') }}<Input v-model="commit" class="mt-1" maxlength="200"
            /></label>
            <label class="col-span-2"
              >{{ t('bugs.releaseTime') }}
              <span class="text-xs text-muted">{{ t('bugs.releaseNow') }}</span>
              <Input v-model="deployedAt" class="mt-1" type="datetime-local" />
            </label>
            <label class="col-span-2"
              >{{ t('bugs.releaseNote')
              }}<Textarea v-model="note" class="mt-1" rows="2" maxlength="2000"
            /></label>
          </form>
          <Alert v-if="problem">{{ problem }}</Alert>
          <Alert v-if="error">{{ plainError(t, error) }}</Alert>
        </AsyncState>
      </div>
      <template #footer>
        <Button variant="ghost" :disabled="saving" @click="emit('close')">{{
          history ? t('actions.close') : t('actions.cancel')
        }}</Button>
        <Button
          v-if="!history"
          type="submit"
          form="bug-release"
          :disabled="!envID || !!problem"
          :pending="saving"
          >{{ t('bugs.recordRelease') }}</Button
        >
      </template>
    </Dialog>
  </Teleport>
</template>
