<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import AsyncState from '@/components/AsyncState.vue'
import RequirementBody from '@/components/RequirementBody.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { useProjectLists } from '@/lib/work-list'
import BugAction from '@/pages/bugs/BugAction.vue'
import BugReleaseDialog from '@/pages/bugs/BugReleaseDialog.vue'
import QuickPhase from '@/pages/requirements/QuickPhase.vue'
import RequirementHandoff from '@/pages/requirements/RequirementHandoff.vue'

const props = defineProps<{ item: components['schemas']['WorkItem']; readOnly: boolean }>()
const emit = defineEmits<{ returned: [message: string]; completed: [id: string]; refresh: [] }>()
const client = useQueryClient()
const { t } = useI18n()
const { project, kind, id, code } = props.item
const action = ref('')
const attachments = ref<InstanceType<typeof AttachmentList>>()
const { projectInfo, people, versions } = useProjectLists(
  computed(() => project),
  computed(() => !props.readOnly && (kind === 'handoff' || action.value === 'assign')),
  computed(
    () =>
      !props.readOnly &&
      (kind === 'handoff' || action.value === 'release' || action.value === 'resolve'),
  ),
  kind === 'handoff' && !props.readOnly,
)
const evidence = defineModel<string>('evidence', { default: '' })
const saving = ref(false)
const saveError = ref<unknown>()
const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => ['projects', project, 'workPanel', kind, id, props.item.rowVersion]),
  queryFn: async ({ signal }) => {
    if (kind === 'bug') {
      const bug = await call(
        api.GET('/api/projects/{project}/bugs/{bug}', {
          params: { path: { project, bug: code } },
          signal,
        }),
      )
      return { bug }
    }
    if (kind === 'handoff') {
      const req = await call(
        api.GET('/api/projects/{project}/requirements/{req}', {
          params: { path: { project, req: code } },
          signal,
        }),
      )
      return { req }
    }
    const task = await call(
      api.GET('/api/projects/{project}/tasks/{taskId}', {
        params: { path: { project, taskId: id } },
        signal,
      }),
    )
    return { task }
  },
})
const bug = computed(() => data.value?.bug)
const req = computed(() => data.value?.req)
const task = computed(() => data.value?.task)
const stale = computed(() => {
  const row = bug.value ?? req.value ?? task.value
  return row && (row.id !== id || (!props.readOnly && row.rowVersion !== props.item.rowVersion))
})
const rich = computed(() => bug.value?.stepsHtml || req.value?.bodyHtml)
async function complete() {
  if (props.readOnly || saving.value || !evidence.value.trim()) return
  saving.value = true
  saveError.value = undefined
  try {
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/complete', {
        params: { path: { project, taskId: id } },
        body: { evidence: evidence.value.trim() },
      }),
    )
    succeeded(t('done.completed'))
    emit('completed', id)
    await Promise.all([
      client.invalidateQueries({ queryKey: ['my'] }),
      client.invalidateQueries({ queryKey: ['projects', project] }),
    ])
  } catch (err) {
    saveError.value = err
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="text-sm [overflow-wrap:anywhere]" data-testid="work-panel">
    <AsyncState :pending="isPending" :error="error" @retry="refetch()">
      <div v-if="stale" class="flex items-center gap-3">
        <span>{{ t('my.stale') }}</span><Button @click="emit('refresh')">{{
          t('my.reload')
        }}</Button>
      </div>
      <template v-else-if="bug || req">
        <div v-if="bug" class="mb-4 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
          <span v-if="bug.reporterName">{{ t('bug.reporter') }} · {{ bug.reporterName }}</span>
          <span v-if="bug.resolution"
            >{{ t('bug.resolution') }} · {{ t(`bug.resolutionValue.${bug.resolution}`) }}</span
          >
          <span v-if="bug.resolverName">{{ t('bug.resolver') }} · {{ bug.resolverName }}</span>
        </div>
        <div v-if="bug && !readOnly" class="mb-4 flex flex-wrap items-center gap-2">
          <Button v-if="bug.allowedActions.includes('resolve')" @click="action = 'resolve'">{{
            t('bug.resolve')
          }}</Button>
          <Button
            v-if="bug.allowedActions.includes('assign')"
            variant="ghost"
            @click="action = 'assign'"
            >{{ t('bug.assign') }}</Button
          >
          <Button
            v-if="item.status === 'release' && bug.allowedActions.includes('release')"
            @click="action = 'release'"
            >{{ t('bugs.recordRelease') }}</Button
          >
          <Button
            v-if="item.status !== 'release' && bug.allowedActions.includes('close')"
            @click="action = 'close'"
            >{{ t('bug.close') }}</Button
          >
          <Button
            v-if="bug.allowedActions.includes('reactivate')"
            variant="ghost"
            @click="action = 'reactivate'"
            >{{ t('bug.reactivate') }}</Button
          >
          <BugReleaseDialog
            v-if="action === 'release'"
            :project="project"
            :items="[bug]"
            :versions="versions?.items"
            :history="false"
            @close="action = ''"
          />
          <BugAction
            v-else-if="action"
            v-model="action"
            :project="project"
            :items="[bug]"
            :people="people"
            :versions="versions?.items"
          />
        </div>
        <div v-if="req && !readOnly" class="mb-3 space-y-2">
          <QuickPhase
            :project="project"
            :item="req"
            :versions="versions?.items"
            :manager="projectInfo?.myRole === 'manager'"
            :people="people"
          />
          <RequirementHandoff
            :project="project"
            :items="[req]"
            :people="people"
            detail
            @returned="emit('returned', t('my.returnedTo', { code, name: $event }))"
          />
        </div>
        <div class="space-y-3 border-t border-line pt-4">
          <h3 class="font-semibold">{{ bug ? t('bug.steps') : t('requirement.body') }}</h3>
          <RequirementBody v-if="rich" :html="rich" :images="attachments?.imageUrls ?? new Map()" />
          <p v-else class="whitespace-pre-wrap">
            {{ bug?.steps || req?.body || t('states.none') }}
          </p>
          <p v-if="readOnly && req?.handoffNote" class="whitespace-pre-wrap">
            {{ t('my.handoffNote') }}{{ req.handoffNote }}
          </p>
          <div v-if="req?.acceptance">
            <strong>{{ t('requirement.acceptance') }}</strong>
            <p class="whitespace-pre-wrap">{{ req.acceptance }}</p>
          </div>
          <AttachmentList
            ref="attachments"
            :project="project"
            :object-id="id"
            :object-type="bug ? 'bug' : 'requirement'"
            read-only
            :paste-enabled="false"
          />
        </div>
      </template>
      <form v-else-if="task" class="grid gap-2" @submit.prevent="complete">
        <p v-if="task.doneWhen">{{ t('task.doneWhen') }} · {{ task.doneWhen }}</p>
        <p v-if="readOnly && task.evidence" class="whitespace-pre-wrap">
          {{ t('task.evidence') }} · {{ task.evidence }}
        </p>
        <template v-if="!readOnly && task.allowedActions.includes('complete')">
          <Alert v-if="saveError">{{ plainError(t, saveError) }}</Alert>
          <label
            >{{ t('task.evidence')
            }}<Textarea v-model="evidence" class="mt-2" rows="5" :disabled="saving" required
          /></label>
          <Button
            class="justify-self-start"
            type="submit"
            :pending="saving"
            :disabled="!evidence.trim()"
            >{{ t('actions.complete') }}</Button
          >
        </template>
      </form>
    </AsyncState>
  </div>
</template>
