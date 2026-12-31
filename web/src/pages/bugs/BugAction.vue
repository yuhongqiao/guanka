<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import Textarea from '@/components/ui/textarea.vue'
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
  versions?: components['schemas']['Version'][]
  modules?: components['schemas']['BugModule'][]
  batch?: boolean
}>()
// Keep the revisions the reviewer saw, even if the list refreshes in the background.
const snapshot = [...props.items]
const first = snapshot[0]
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
const router = useRouter()
const fixedVersion = ref('')
const moduleId = ref('keep')
const priority = ref('')
const newTitle = ref(
  action.value === 'copy'
    ? Array.from(t('bugs.newCopy', { title: first?.title ?? '' }))
        .slice(0, 200)
        .join('')
    : (first?.title ?? ''),
)
const title = computed(() => {
  if (props.batch) {
    if (action.value === 'edit') return t('bugs.batchEdit')
    if (action.value === 'close') return t('bugs.batchClose')
    if (action.value === 'reactivate') return t('bugs.batchReactivate')
    return action.value === 'assign' ? t('bugs.batchAssign') : t('bugs.batchResolve')
  }
  if (action.value === 'confirm') return t('bugs.confirm')
  if (action.value === 'copy') return t('bugs.copy')
  if (action.value === 'convert') return t('bugs.convert')
  if (action.value === 'delete') return t('bug.delete')
  if (action.value === 'restore') return t('bug.restore')
  if (action.value === 'assign') return t('bug.assign')
  if (action.value === 'resolve') return t('bug.resolve')
  return action.value === 'close' ? t('bug.close') : t('bug.reactivate')
})
const invalid = computed(
  () =>
    !snapshot.length ||
    (action.value === 'edit' && moduleId.value === 'keep' && !priority.value) ||
    (['copy', 'convert'].includes(action.value) && !newTitle.value.trim()) ||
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
  const items = snapshot.map(({ code, rowVersion }) => ({ code, rowVersion }))
  const rowVersion = first.rowVersion
  let destination = ''
  try {
    switch (action.value) {
      case 'confirm':
        await call(
          api.POST('/api/projects/{project}/bugs/{bug}/confirm', { params, body: { rowVersion } }),
        )
        break
      case 'copy': {
        const created = await call(
          api.POST('/api/projects/{project}/bugs/{bug}/copy', {
            params,
            body: { rowVersion, title: newTitle.value.trim() },
          }),
        )
        destination = '/projects/' + project + '/bugs/' + created.code
        break
      }
      case 'convert': {
        const created = await call(
          api.POST('/api/projects/{project}/bugs/{bug}/convert', {
            params,
            body: { rowVersion, title: newTitle.value.trim() },
          }),
        )
        destination = '/projects/' + project + '/requirements/' + created.code
        break
      }
      case 'edit':
        await call(
          api.POST('/api/projects/{project}/bug-batches/update', {
            params,
            body: {
              items,
              moduleId: moduleId.value === 'keep' ? undefined : moduleId.value,
              priority: priority.value ? Number(priority.value) : undefined,
            },
          }),
        )
        break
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
          fixedVersion:
            resolution.value === 'fixed' && fixedVersion.value ? fixedVersion.value : undefined,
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
        if (props.batch)
          await call(
            api.POST('/api/projects/{project}/bug-batches/close', { params, body: { items } }),
          )
        else
          await call(
            api.POST('/api/projects/{project}/bugs/{bug}/close', { params, body: { rowVersion } }),
          )
        break
      case 'reactivate':
        if (props.batch)
          await call(
            api.POST('/api/projects/{project}/bug-batches/reactivate', {
              params,
              body: { items, reason: reason.value.trim() },
            }),
          )
        else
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
    void client.invalidateQueries({ queryKey: ['my'] })
    if (destination) void router.push(destination)
    if (saved === 'delete' || saved === 'restore') {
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
          ['bug', 'bugs', 'activity', 'board', 'cases', 'test-runs'].includes(String(kind)) ||
          (kind === 'requirements' && (saved === 'convert' || q.queryKey[3] === 'list'))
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
      {{
        batch ? t('bugs.selected', { count: snapshot.length }) : first?.code + ' · ' + first?.title
      }}
    </p>
    <ul v-if="batch" class="mb-4 max-h-40 overflow-auto rounded-lg border bg-canvas p-2 text-sm">
      <li v-for="b in snapshot" :key="b.code" class="flex gap-2 py-0.5">
        <span class="shrink-0 text-muted">{{ b.code }}</span>
        <span class="min-w-0 flex-1 break-words">{{ b.title }}</span>
        <span v-if="b.resolution" class="max-w-[40%] break-words text-right text-xs text-muted">
          {{ t(`bugs.resolutionValue.${b.resolution}`) }}
          <span v-if="b.fixedVersion"> · {{ b.fixedVersion }}</span>
        </span>
      </li>
    </ul>
    <p v-if="action === 'confirm'" class="text-sm text-muted">{{ t('bugs.confirmHint') }}</p>
    <div v-else-if="action === 'copy' || action === 'convert'" class="space-y-2">
      <Label for="derive-title">{{ action === 'copy' ? t('bugs.name') : t('bugs.newName') }}</Label>
      <Input
        id="derive-title"
        v-model="newTitle"
        maxlength="200"
        @keydown.enter.prevent="!$event.isComposing && save()"
      />
      <p class="text-sm text-muted">
        {{ action === 'copy' ? t('bugs.copyHint') : t('bugs.convertHint') }}
      </p>
    </div>
    <div v-else-if="action === 'edit'" class="grid grid-cols-2 gap-3">
      <Label for="batch-module"
        >{{ t('bugs.module') }}
        <Select id="batch-module" v-model="moduleId">
          <option value="keep">{{ t('bugs.keep') }}</option>
          <option value="">{{ t('bugs.unclassified') }}</option>
          <option v-for="m in modules" :key="m.id" :value="m.id">{{ m.name }}</option>
        </Select>
      </Label>
      <Label for="batch-priority"
        >{{ t('bugs.priority') }}
        <Select id="batch-priority" v-model="priority">
          <option value="">{{ t('bugs.keep') }}</option>
          <option v-for="n in 4" :key="n" :value="String(n)">P{{ n }}</option>
        </Select>
      </Label>
    </div>
    <template v-else-if="action === 'assign'">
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
      <Label for="resolve-kind">{{ t('bugs.resolution') }}</Label>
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
      <Label v-if="resolution === 'fixed'" for="fix-version" class="mt-3 block"
        >{{ t('bugs.fixedVersion') }}
        <Select id="fix-version" v-model="fixedVersion">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="v in versions" :key="v.id" :value="v.code">{{ v.code }}</option>
        </Select>
      </Label>
      <Label v-if="resolution === 'duplicate'" for="bug-duplicate"
        >{{ t('bug.duplicate') }}<Input id="bug-duplicate" v-model="duplicate"
      /></Label>
    </template>
    <p v-else-if="action === 'delete'" class="text-sm text-muted">{{ t('bug.deleteHint') }}</p>
    <p v-else-if="action === 'restore'" class="text-sm text-muted">{{ t('bug.restoreHint') }}</p>
    <p v-else-if="action === 'close'" class="text-sm">{{ t('bug.closeHint') }}</p>
    <div v-else class="space-y-2">
      <Label for="reactivate-reason">{{ t('bug.reason') }}</Label>
      <Textarea
        id="reactivate-reason"
        v-model="reason"
        data-testid="reactivate-reason"
        rows="4"
        maxlength="500"
        :placeholder="t('bugs.returnReason')"
      />
      <p class="text-sm text-muted">{{ t('bugs.returnHint') }}</p>
    </div>
    <template #footer>
      <Button variant="ghost" :disabled="busy" @click="action = ''">{{
        t('actions.cancel')
      }}</Button>
      <Button
        :variant="action === 'close' || action === 'delete' ? 'danger' : 'primary'"
        :pending="busy"
        :disabled="invalid"
        @click="save"
        >{{
          batch && action !== 'close' && action !== 'reactivate' ? t('bugs.save') : title
        }}</Button
      >
    </template>
  </Dialog>
</template>
