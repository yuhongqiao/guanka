<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { useListReturn } from '@/lib/work-list'
import { api, call } from '@/api/client'
import BugAction from '@/pages/bugs/BugAction.vue'
import BugReleaseDialog from '@/pages/bugs/BugReleaseDialog.vue'
import BugReleaseStatus from '@/pages/bugs/BugReleaseStatus.vue'
import RequirementPicker from '@/pages/bugs/RequirementPicker.vue'
import { useProjectLists } from '@/lib/work-list'
import ActorName from '@/components/ActorName.vue'
import BugComments from '@/pages/bugs/BugComments.vue'
import RequirementBody from '@/components/RequirementBody.vue'
import { useAttachmentQueue } from '@/components/attachments/queue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Sheet from '@/components/ui/sheet.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import BugModuleSelect from '@/pages/bugs/BugModuleSelect.vue'
import Select from '@/components/ui/select.vue'
import { showDateTime, showWhen } from '@/lib/date'
import { projectWritable } from '@/lib/phases'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const RequirementEditor = defineAsyncComponent(() => import('@/components/RequirementEditor.vue'))
const images = useAttachmentQueue()
const attachments = ref<InstanceType<typeof AttachmentList>>()
const saving = ref(false)
const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const listReturn = useListReturn('bugs')
const project = computed(() => String(route.params.project ?? ''))
const code = computed(() => String(route.params.bugId ?? ''))
const error = ref<unknown>(null)
const action = ref('')
const showEdit = ref(false)
const { projectInfo, people, versions } = useProjectLists(
  project,
  computed(() => showEdit.value || action.value === 'assign'),
  computed(() => showEdit.value || action.value === 'resolve' || action.value === 'release'),
)
watch([project, code], () => {
  action.value = ''
  showEdit.value = false
  images.clear()
})
const edit = reactive({
  rowVersion: 0,
  title: '',
  steps: '',
  severity: '3',
  priority: '3',
  kind: 'code',
  moduleId: '',
  version: '',
  requirement: '',
  task: '',
  dueOn: '',
})

const {
  data: bug,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'bug', code.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project: project.value, bug: code.value } },
      }),
    ),
})

const { data: history } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'activity', 'bug', bug.value?.id]),
  enabled: computed(() => Boolean(bug.value?.id)),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/activity', {
        params: {
          path: { project: project.value },
          query: { objectType: 'bug', objectId: bug.value?.id, limit: '50' },
        },
      }),
    ),
})

function allows(action: string) {
  return bug.value?.allowedActions?.includes(action) ?? false
}

function actionText(action: string) {
  const name = action.startsWith('bug.') ? action.slice(4) : action
  const key = `bug.action.${name}`
  const text = translate(key)
  return text === key ? action : text
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'bug', code.value] })
  await queryClient.invalidateQueries({
    queryKey: ['projects', project.value],
    predicate: (q) => ['bugs', 'cases', 'test-runs'].includes(String(q.queryKey[2])),
  })
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'activity'] })
  await queryClient.invalidateQueries({
    queryKey: ['projects', project.value, 'requirements', 'list'],
  })
}

function startEdit() {
  if (!bug.value?.code) return
  images.clear()
  edit.rowVersion = bug.value.rowVersion
  edit.title = bug.value.title
  edit.steps = bug.value.steps ?? ''
  edit.severity = String(bug.value.severity)
  edit.priority = String(bug.value.priority)
  edit.kind = bug.value.kind
  edit.moduleId = bug.value.moduleId ?? ''
  edit.version = bug.value.version ?? ''
  edit.requirement = bug.value.requirement ?? ''
  edit.task = bug.value.task ?? ''
  edit.dueOn = bug.value.dueOn ?? ''
  error.value = null
  showEdit.value = true
}

async function saveEdit() {
  const row = bug.value
  if (!row || saving.value) return
  const path = { project: project.value, bug: code.value }
  saving.value = true
  error.value = null
  try {
    if (images.images.size) {
      images.prepareImages(edit.steps)
      const ok = await images.upload(path.project, 'bug', row.id)
      await queryClient.invalidateQueries({
        queryKey: ['attachments', path.project, 'bug', row.id],
      })
      if (!ok) throw images.error
      if (bug.value?.id !== row.id) return
    }
    await call(
      api.PATCH('/api/projects/{project}/bugs/{bug}', {
        params: { path },
        body: {
          title: edit.title,
          steps: edit.steps,
          severity: Number(edit.severity),
          priority: Number(edit.priority),
          kind: edit.kind,
          moduleId: edit.moduleId,
          version: edit.version,
          requirement: edit.requirement,
          task: edit.task,
          dueOn: edit.dueOn,
          rowVersion: edit.rowVersion,
        },
      }),
    )
    images.clear()
    showEdit.value = false
    succeeded(translate('actions.saved'))
    await refresh()
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="listReturn"
    :missing-label="t('bug.missingBack')"
    @retry="refetch()"
  >
    <DetailPage v-if="bug?.code" :crumbs="[{ label: t('bug.back'), to: listReturn }]">
      <template #title>
        <h1 class="text-xl font-semibold text-ink">{{ bug.code }} {{ bug.title }}</h1>
      </template>
      <template #actions>
        <Button v-if="allows('edit')" variant="ghost" @click="startEdit">{{
          t('bug.edit')
        }}</Button>
        <Button v-if="allows('confirm')" variant="ghost" @click="action = 'confirm'">{{
          t('bugs.confirm')
        }}</Button>
        <Button v-if="allows('assign')" variant="ghost" @click="action = 'assign'">{{
          t('bug.assign')
        }}</Button>
        <Button v-if="allows('resolve')" @click="action = 'resolve'">{{ t('bug.resolve') }}</Button>
        <Button v-if="allows('close')" @click="action = 'close'">{{ t('bug.close') }}</Button>
        <Button v-if="allows('reactivate')" variant="ghost" @click="action = 'reactivate'">
          {{ t('bug.reactivate') }}
        </Button>
        <Button
          v-if="allows('delete')"
          variant="ghost"
          class="text-danger"
          data-testid="delete-bug"
          @click="action = 'delete'"
          >{{ t('bug.delete') }}</Button
        >
      </template>
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <div class="space-y-4">
        <div class="flex flex-wrap items-center gap-4 text-sm">
          <h2 class="mr-auto text-base font-semibold">{{ t('bug.steps') }}</h2>
          <button
            v-if="allows('copy')"
            class="text-primary hover:underline"
            @click="action = 'copy'"
          >
            {{ t('bugs.copy') }}
          </button>
          <button
            v-if="allows('convert')"
            class="text-primary hover:underline"
            @click="action = 'convert'"
          >
            {{ t('bugs.convert') }}
          </button>
          <RouterLink
            v-if="bug.convertedRequirement"
            class="text-primary hover:underline"
            :to="'/projects/' + project + '/requirements/' + bug.convertedRequirement"
            >{{ t('bugs.converted') }} · {{ bug.convertedRequirement }}</RouterLink
          >
        </div>
        <RequirementBody
          v-if="bug.stepsHtml"
          class="bug-steps"
          :html="bug.stepsHtml"
          :images="attachments?.imageUrls ?? new Map()"
        />
        <p v-else-if="bug.steps" class="whitespace-pre-wrap text-sm leading-relaxed">
          {{ bug.steps }}
        </p>
        <p v-else class="text-sm text-muted">{{ t('bug.noSteps') }}</p>
        <AttachmentList
          ref="attachments"
          :project="project"
          object-type="bug"
          :object-id="bug.id"
        />
        <p v-if="bug.confirmedAt" class="text-sm text-muted">
          {{ t('bugs.confirmed') }} · {{ bug.confirmerName }} ·
          {{ showWhen(bug.confirmedAt, new Date(), t('time.yesterday')) }}
        </p>
        <p v-if="bug.resolution" class="text-sm">
          {{ t('bug.resolution') }}：{{ t(`bug.resolutionValue.${bug.resolution}`) }}
          <span v-if="bug.fixedVersion">
            · {{ t('bugs.fixedVersion') }}：{{ bug.fixedVersion }}</span
          >
          <span v-if="bug.duplicateOf">{{ bug.duplicateOf }}</span>
        </p>
        <BugComments
          :key="bug.id"
          :project="project"
          :code="code"
          :writable="
            !!projectInfo && projectWritable(projectInfo.status) && projectInfo.myRole !== 'guest'
          "
        />
        <h2 class="text-base font-semibold">{{ t('bug.history') }}</h2>
        <ul class="space-y-1 text-sm">
          <li v-for="item in history?.items ?? []" :key="item.id">
            {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
            <ActorName :name="item.actorName" :kind="item.actorKind" :owner="item.ownerName" />
            {{ actionText(item.action) }}
            <span v-if="item.note?.fixedVersion" class="break-words">
              · {{ t('bugs.fixedVersion') }} {{ item.note.fixedVersion }}</span
            >
            <span v-if="item.note?.reason" class="break-words"> · {{ item.note.reason }}</span>
          </li>
        </ul>
      </div>
      <template #aside>
        <dl class="space-y-2 py-3 text-sm">
          <div>
            <dt class="text-muted">{{ t('bug.status') }}</dt>
            <dd>
              <span class="status" :data-status="bug.status">
                <StatusIcon :status="bug.status" />
                {{ t(`bug.statusValue.${bug.status}`) }}
              </span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bugs.release') }}</dt>
            <dd><BugReleaseStatus :item="bug" @action="action = $event" /></dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.severity') }}</dt>
            <dd>
              <span class="sev" :class="`sev-${bug.severity}`">{{ bug.severity }}</span>
              {{ t(`bug.severityLevel.${bug.severity}`) }}
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.priority') }}</dt>
            <dd>{{ bug.priority }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.kind') }}</dt>
            <dd>{{ t(`bug.kindValue.${bug.kind}`) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.assignee') }}</dt>
            <dd>
              <ActorName
                v-if="bug.assigneeName"
                :name="bug.assigneeName"
                :kind="bug.assigneeKind"
                :owner="bug.assigneeOwner"
              />
              <span v-else>—</span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.reporter') }}</dt>
            <dd>
              <ActorName
                v-if="bug.reporterName"
                :name="bug.reporterName"
                :kind="bug.reporterKind"
                :owner="bug.reporterOwner"
              />
              <span v-else>—</span>
            </dd>
          </div>
          <div v-if="bug.importSource">
            <dt class="text-muted">{{ t('bug.importSource') }}</dt>
            <dd class="[overflow-wrap:anywhere]">
              {{ bug.importSource }} #{{ bug.externalId }}
              <time class="block text-xs text-muted" :datetime="bug.createdAt">
                {{ t('bug.created') }} {{ showDateTime(bug.createdAt) }}
              </time>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bugs.module') }}</dt>
            <dd class="[overflow-wrap:anywhere]">{{ bug.moduleName || t('bugs.unclassified') }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.version') }}</dt>
            <dd>{{ bug.version || '—' }}</dd>
          </div>
          <div v-if="bug.sprint">
            <dt class="text-muted">{{ t('bug.sprint') }}</dt>
            <dd data-testid="bug-sprint">
              {{ [bug.version, bug.sprint].filter(Boolean).join(' ') }}
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.requirement') }}</dt>
            <dd>
              <RouterLink
                v-if="bug.requirement"
                class="underline"
                :to="`/projects/${project}/requirements/${bug.requirement}`"
              >
                {{ bug.requirement }}
              </RouterLink>
              <span v-else>—</span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.task') }}</dt>
            <dd>{{ bug.task || '—' }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.case') }}</dt>
            <dd>
              <RouterLink
                v-if="bug.sourceCase"
                class="underline"
                :to="`/projects/${project}/cases/${bug.sourceCase}`"
              >
                {{ bug.sourceCase }}
              </RouterLink>
              <span v-else>{{ t('bug.noCase') }}</span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.due') }}</dt>
            <dd>{{ bug.dueOn || '—' }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.activations') }}</dt>
            <dd>{{ bug.activations }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.resolver') }}</dt>
            <dd data-testid="bug-resolver">
              <ActorName
                v-if="bug.resolverName"
                :name="bug.resolverName"
                :kind="bug.resolverKind"
                :owner="bug.resolverOwner"
              />
              <span v-else>—</span>
              {{
                bug.importSource
                  ? showDateTime(bug.resolvedAt)
                  : showWhen(bug.resolvedAt, new Date(), t('time.yesterday'))
              }}
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.closer') }}</dt>
            <dd>
              <ActorName
                v-if="bug.closerName"
                :name="bug.closerName"
                :kind="bug.closerKind"
                :owner="bug.closerOwner"
              />
              <span v-else>—</span>
              {{
                bug.importSource
                  ? showDateTime(bug.closedAt)
                  : showWhen(bug.closedAt, new Date(), t('time.yesterday'))
              }}
            </dd>
          </div>
        </dl>
      </template>
    </DetailPage>
  </AsyncState>

  <Sheet
    v-if="showEdit"
    :open="showEdit"
    editor
    :title="t('bug.edit')"
    @close="!saving && (showEdit = false)"
  >
    <div class="intake-form">
      <fieldset class="intake-content" :disabled="saving">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="bug-title"
          >{{ t('bugs.name') }}<Input id="bug-title" v-model="edit.title" data-testid="bug-title"
        /></Label>
        <div class="space-y-1">
          <Label for="bug-steps">{{ t('bug.steps') }}</Label>
          <RequirementEditor
            v-model="edit.steps"
            field-id="bug-steps"
            :label="t('bug.steps')"
            :images="images.images"
            :saved="attachments?.imageUrls"
            :disabled="saving"
            :placeholder="t('bugs.stepsHint')"
          />
        </div>
      </fieldset>
      <fieldset class="intake-properties" :disabled="saving">
        <div class="space-y-1">
          <Label for="bug-severity">{{ t('bug.severity') }}</Label>
          <Select id="bug-severity" v-model="edit.severity" :aria-label="t('bug.severity')">
            <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
              {{ t(`bug.severityLevel.${level}`) }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="bug-priority">{{ t('bug.priority') }}</Label>
          <Select id="bug-priority" v-model="edit.priority" :aria-label="t('bug.priority')">
            <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
              {{ level }}
            </option>
          </Select>
        </div>
        <BugModuleSelect v-model="edit.moduleId" :project="project" />
        <div class="space-y-1">
          <Label for="bug-kind">{{ t('bug.kind') }}</Label>
          <Select id="bug-kind" v-model="edit.kind" :aria-label="t('bug.kind')">
            <option
              v-for="kind in ['code', 'design', 'config', 'performance', 'security', 'other']"
              :key="kind"
              :value="kind"
            >
              {{ t(`bug.kindValue.${kind}`) }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="bug-version">{{ t('bug.version') }}</Label>
          <Select id="bug-version" v-model="edit.version" :aria-label="t('bug.version')">
            <option value="">{{ t('states.notSet') }}</option>
            <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="bug-requirement">{{ t('bug.requirement') }}</Label>
          <RequirementPicker
            id="bug-requirement"
            v-model="edit.requirement"
            :project="project"
            :placeholder="t('states.notSet')"
          />
        </div>
        <Label for="bug-task">{{ t('bug.task') }}<Input id="bug-task" v-model="edit.task" /></Label>
        <Label for="bug-due"
          >{{ t('bug.due') }}<Input id="bug-due" v-model="edit.dueOn" type="date"
        /></Label>
      </fieldset>
    </div>
    <template #footer>
      <Button variant="ghost" type="button" :disabled="saving" @click="showEdit = false">{{
        t('actions.cancel')
      }}</Button>
      <Button :pending="saving" :disabled="!edit.title.trim()" @click="saveEdit">{{
        t('bug.save')
      }}</Button>
    </template>
  </Sheet>

  <BugReleaseDialog
    v-if="bug && (action === 'release' || action === 'history')"
    :project="project"
    :items="[bug]"
    :history="action === 'history'"
    :versions="versions?.items"
    @close="action = ''"
  />
  <BugAction
    v-else-if="action && bug"
    v-model="action"
    :project="project"
    :items="[bug]"
    :versions="versions?.items"
    :people="people"
    @saved="$event === 'delete' && $router.replace(listReturn)"
  />
</template>
