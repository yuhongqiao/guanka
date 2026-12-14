<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import BugAction from '@/pages/bugs/BugAction.vue'
import RequirementPicker from '@/pages/bugs/RequirementPicker.vue'
import { useProjectLists } from '@/lib/work-list'
import ActorName from '@/components/ActorName.vue'
import CommentBox from '@/components/CommentBox.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import { showWhen } from '@/lib/date'
import { projectWritable } from '@/lib/phases'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const project = computed(() => String(route.params.project ?? ''))
const code = computed(() => String(route.params.bugId ?? ''))
const error = ref<unknown>(null)
const comment = ref('')
const action = ref('')
const showEdit = ref(false)
const { projectInfo, people, versions } = useProjectLists(
  project,
  computed(() => showEdit.value || action.value === 'assign'),
  showEdit,
)
const edit = reactive({
  title: '',
  steps: '',
  severity: '3',
  priority: '3',
  kind: 'code',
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

const { data: comments } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'comments', 'bug', code.value]),
  enabled: computed(() => Boolean(bug.value?.id)),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/comments', {
        params: { path: { project: project.value }, query: { target: `bug:${code.value}` } },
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
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'bugs'] })
  await queryClient.invalidateQueries({
    queryKey: ['projects', project.value, 'comments', 'bug', code.value],
  })
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'activity'] })
}

function startEdit() {
  if (!bug.value?.code) return
  edit.title = bug.value.title
  edit.steps = bug.value.steps ?? ''
  edit.severity = String(bug.value.severity)
  edit.priority = String(bug.value.priority)
  edit.kind = bug.value.kind
  edit.version = bug.value.version ?? ''
  edit.requirement = bug.value.requirement ?? ''
  edit.task = bug.value.task ?? ''
  edit.dueOn = bug.value.dueOn ?? ''
  error.value = null
  showEdit.value = true
}

async function saveEdit() {
  if (!bug.value) return
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project: project.value, bug: code.value } },
        body: {
          title: edit.title,
          steps: edit.steps,
          severity: Number(edit.severity),
          priority: Number(edit.priority),
          kind: edit.kind,
          version: edit.version,
          requirement: edit.requirement,
          task: edit.task,
          dueOn: edit.dueOn,
          rowVersion: bug.value.rowVersion,
        },
      }),
    )
    showEdit.value = false
    succeeded(translate('actions.saved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function sendComment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/comments', {
        params: { path: { project: project.value } },
        body: { target: `bug:${code.value}`, body: comment.value },
      }),
    )
    comment.value = ''
    succeeded(translate('done.commented'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="`/projects/${project}/bugs`"
    :missing-label="t('bug.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="bug?.code"
      :crumbs="[{ label: t('bug.back'), to: `/projects/${project}/bugs` }]"
    >
      <template #title>
        <h1 class="text-xl font-semibold text-ink">{{ bug.code }} {{ bug.title }}</h1>
      </template>
      <template #actions>
        <Button v-if="allows('edit')" variant="ghost" @click="startEdit">{{
          t('bug.edit')
        }}</Button>
        <Button v-if="allows('assign')" variant="ghost" @click="action = 'assign'">{{
          t('bug.assign')
        }}</Button>
        <Button v-if="allows('resolve')" @click="action = 'resolve'">{{ t('bug.resolve') }}</Button>
        <Button v-if="allows('close')" @click="action = 'close'">{{ t('bug.close') }}</Button>
        <Button v-if="allows('reactivate')" variant="ghost" @click="action = 'reactivate'">
          {{ t('bug.reactivate') }}
        </Button>
      </template>
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <div class="space-y-4">
        <h2 class="text-base font-semibold">{{ t('bug.steps') }}</h2>
        <!-- The server already stripped scripts from stepsHtml. -->
        <!-- eslint-disable-next-line vue/no-v-html -->
        <div v-if="bug.stepsHtml" class="bug-steps md-body" v-html="bug.stepsHtml" />
        <p v-else-if="bug.steps" class="whitespace-pre-wrap text-sm leading-relaxed">
          {{ bug.steps }}
        </p>
        <p v-else class="text-sm text-muted">{{ t('bug.noSteps') }}</p>
        <AttachmentList :project="project" object-type="bug" :object-id="bug.id" />
        <p v-if="bug.resolution" class="text-sm">
          {{ t('bug.resolution') }}：{{ t(`bug.resolutionValue.${bug.resolution}`) }}
          <span v-if="bug.duplicateOf">{{ bug.duplicateOf }}</span>
        </p>
        <h2 class="text-base font-semibold">{{ t('bug.comment') }}</h2>
        <ul class="space-y-2">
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
        <CommentBox
          v-if="projectWritable(projectInfo?.status) && projectInfo?.myRole !== 'guest'"
          v-model="comment"
          hide-label
          :label="t('bug.comment')"
          input-id="bug-comment"
          testid="comment-body"
          @send="sendComment"
        />
        <h2 class="text-base font-semibold">{{ t('bug.history') }}</h2>
        <ul class="space-y-1 text-sm">
          <li v-for="item in history?.items ?? []" :key="item.id">
            {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
            <ActorName :name="item.actorName" :kind="item.actorKind" :owner="item.ownerName" />
            {{ actionText(item.action) }}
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
              {{ showWhen(bug.resolvedAt, new Date(), t('time.yesterday')) }}
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('bug.closer') }}</dt>
            <dd>
              <ActorName v-if="bug.closerName" :name="bug.closerName" />
              <span v-else>—</span>
              {{ showWhen(bug.closedAt, new Date(), t('time.yesterday')) }}
            </dd>
          </div>
        </dl>
      </template>
    </DetailPage>
  </AsyncState>

  <Dialog :open="showEdit" :title="t('bug.edit')" @close="showEdit = false">
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <div class="mt-3 space-y-3">
      <Label for="bug-title"
        >{{ t('bugs.name') }}<Input id="bug-title" v-model="edit.title" data-testid="bug-title"
      /></Label>
      <Label for="bug-steps">
        {{ t('bug.steps') }}
        <textarea
          id="bug-steps"
          v-model="edit.steps"
          rows="6"
          class="w-full rounded-lg border border-line px-3 py-2 text-sm"
        />
      </Label>
      <Select id="bug-severity" v-model="edit.severity" :aria-label="t('bug.severity')">
        <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
          {{ t(`bug.severityLevel.${level}`) }}
        </option>
      </Select>
      <Select id="bug-priority" v-model="edit.priority" :aria-label="t('bug.priority')">
        <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
          {{ level }}
        </option>
      </Select>
      <Select id="bug-kind" v-model="edit.kind" :aria-label="t('bug.kind')">
        <option
          v-for="kind in ['code', 'design', 'config', 'performance', 'security', 'other']"
          :key="kind"
          :value="kind"
        >
          {{ t(`bug.kindValue.${kind}`) }}
        </option>
      </Select>
      <Select id="bug-version" v-model="edit.version" :aria-label="t('bug.version')">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }}
        </option>
      </Select>
      <RequirementPicker
        id="bug-requirement"
        v-model="edit.requirement"
        :project="project"
        :placeholder="t('states.notSet')"
      />
      <Label for="bug-task">{{ t('bug.task') }}<Input id="bug-task" v-model="edit.task" /></Label>
      <Label for="bug-due"
        >{{ t('bug.due') }}<Input id="bug-due" v-model="edit.dueOn" type="date"
      /></Label>
    </div>
    <template #footer>
      <Button variant="ghost" type="button" @click="showEdit = false">{{
        t('actions.cancel')
      }}</Button>
      <Button @click="saveEdit">{{ t('bug.save') }}</Button>
    </template>
  </Dialog>

  <BugAction
    v-if="action && bug"
    v-model="action"
    :project="project"
    :items="[bug]"
    :people="people"
  />
</template>
