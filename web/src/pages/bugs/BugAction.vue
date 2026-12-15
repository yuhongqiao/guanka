<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useQueryClient } from '@tanstack/vue-query'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import { succeeded } from '@/lib/toast'
import { plainError } from '@/lib/errors'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'

type Bug = components['schemas']['Bug']
const props = defineProps<{
  project: string
  items: Bug[]
  people: components['schemas']['Member'][]
  batch?: boolean
}>()
// Keep the revisions the reviewer saw, even if the list refreshes in the background.
const items = props.items.map(({ code, rowVersion }) => ({ code, rowVersion }))
const first = props.items[0]
const action = defineModel<string>({ required: true })
const emit = defineEmits<{ saved: [action: string] }>()
const { t } = useI18n()
const client = useQueryClient()
const error = ref<unknown>()
const busy = ref(false)
const assignee = ref('')
const resolution = ref('fixed')
const duplicate = ref('')
const reason = ref('')
const title = computed(() => {
  if (props.batch) return action.value === 'assign' ? t('bugs.batchAssign') : t('bugs.batchResolve')
  if (action.value === 'delete') return t('bug.delete')
  if (action.value === 'restore') return t('bug.restore')
  if (action.value === 'assign') return t('bug.assign')
  if (action.value === 'resolve') return t('bug.resolve')
  return action.value === 'close' ? t('bug.close') : t('bug.reactivate')
})
const invalid = computed(
  () =>
    !items.length ||
    (action.value === 'assign' && !assignee.value) ||
    (action.value === 'reactivate' && !reason.value.trim()) ||
    (action.value === 'resolve' && resolution.value === 'duplicate' && !duplicate.value.trim()),
)
async function save() {
  if (!first || invalid.value || busy.value) return
  busy.value = true
  error.value = null
  const project = props.project
  const path = { project, bug: first.code }
  const params = { path }
  const rowVersion = first.rowVersion
  try {
    switch (action.value) {
      case 'assign': {
        const [kind, id] = assignee.value.split(':')
        const party = kind === 'agent' ? { agentId: id } : { userId: id }
        if (props.batch)
          await call(
            api.POST('/api/projects/{project}/bug-batches/assign', {
              params,
              body: { items, ...party },
            }),
          )
        else
          await call(
            api.POST('/api/projects/{project}/bugs/{bug}/assign', {
              params,
              body: { rowVersion, ...party },
            }),
          )
        break
      }
      case 'resolve': {
        const result = {
          resolution: resolution.value,
          duplicateOf: resolution.value === 'duplicate' ? duplicate.value.trim() : undefined,
        }
        if (props.batch)
          await call(
            api.POST('/api/projects/{project}/bug-batches/resolve', {
              params,
              body: { items, ...result },
            }),
          )
        else
          await call(
            api.POST('/api/projects/{project}/bugs/{bug}/resolve', {
              params,
              body: { rowVersion, ...result },
            }),
          )
        break
      }
      case 'delete':
        await call(
          api.DELETE('/api/projects/{project}/bugs/{bug}', {
            params: { path, query: { rowVersion } },
          }),
        )
        break
      case 'restore':
        await call(
          api.POST('/api/projects/{project}/bugs/{bug}/restore', { params, body: { rowVersion } }),
        )
        break
      case 'close':
        await call(
          api.POST('/api/projects/{project}/bugs/{bug}/close', { params, body: { rowVersion } }),
        )
        break
      case 'reactivate':
        await call(
          api.POST('/api/projects/{project}/bugs/{bug}/reactivate', {
            params,
            body: { rowVersion, reason: reason.value.trim() },
          }),
        )
        break
      default:
        return
    }
    const result: Record<string, string> = {
      assign: t('done.assigned'),
      resolve: t('bug.resolved'),
      close: t('done.closed'),
      delete: t('bug.deleted'),
      restore: t('bug.restored'),
      reactivate: t('bug.reactivated'),
    }
    succeeded(props.batch ? t('actions.saved') : (result[action.value] ?? t('actions.saved')))
    const saved = action.value
    action.value = ''
    emit('saved', saved)
    if (saved === 'delete' || saved === 'restore') {
      void client.invalidateQueries({ queryKey: ['my'] })
      void client.invalidateQueries({ queryKey: ['portfolio'] })
      void client.invalidateQueries({
        queryKey: ['projects', project, 'bug', first.code],
        refetchType: 'none',
      })
    }
    await client.invalidateQueries({
      queryKey: ['projects', project],
      predicate: (q) => {
        const kind = q.queryKey[2]
        if (saved === 'delete' && kind === 'bug' && q.queryKey[3] === first.code) return false
        return (
          ['bug', 'bugs', 'activity', 'board'].includes(String(kind)) ||
          (kind === 'requirements' && q.queryKey[3] === 'list')
        )
      },
    })
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <Dialog :open="!!action" :title="title" @close="!busy && (action = '')">
    <Alert v-if="error">{{ plainError(t, error) }}</Alert>
    <p class="mb-3 break-words text-sm font-medium">
      {{ batch ? t('bugs.selected', { count: items.length }) : first?.code + ' · ' + first?.title }}
    </p>
    <template v-if="action === 'assign'">
      <Label class="sr-only" for="assign-person">{{ t('bugs.assignee') }}</Label>
      <Select id="assign-person" v-model="assignee" data-testid="assign-person">
        <option value="">{{ t('states.notSet') }}</option>
        <option
          v-for="m in people"
          :key="m.id"
          :value="m.kind === 'agent' ? 'agent:' + m.agentId : 'user:' + m.userId"
        >
          {{ m.name }}
        </option>
      </Select>
    </template>
    <template v-else-if="action === 'resolve'">
      <Label class="sr-only" for="resolve-kind">{{ t('bugs.resolution') }}</Label>
      <Select id="resolve-kind" v-model="resolution" data-testid="resolve-kind">
        <option
          v-for="kind in [
            'fixed',
            'wontfix',
            'duplicate',
            'by_design',
            'not_repro',
            'deferred',
            'external',
          ]"
          :key="kind"
          :value="kind"
        >
          {{ t(`bugs.resolutionValue.${kind}`) }}
        </option>
      </Select>
      <Label v-if="resolution === 'duplicate'" for="bug-duplicate"
        >{{ t('bug.duplicate') }}<Input id="bug-duplicate" v-model="duplicate"
      /></Label>
    </template>
    <p v-else-if="action === 'delete'" class="text-sm text-muted">{{ t('bug.deleteHint') }}</p>
    <p v-else-if="action === 'restore'" class="text-sm text-muted">{{ t('bug.restoreHint') }}</p>
    <p v-else-if="action === 'close'" class="text-sm">{{ t('bug.closeHint') }}</p>
    <Label v-else for="reactivate-reason"
      >{{ t('bug.reason')
      }}<Input id="reactivate-reason" v-model="reason" data-testid="reactivate-reason"
    /></Label>
    <template #footer>
      <Button variant="ghost" :disabled="busy" @click="action = ''">{{
        t('actions.cancel')
      }}</Button>
      <Button
        :variant="action === 'close' || action === 'delete' ? 'danger' : 'primary'"
        :pending="busy"
        :disabled="invalid"
        @click="save"
        >{{ batch ? t('bugs.save') : title }}</Button
      >
    </template>
  </Dialog>
</template>
