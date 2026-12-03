<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import ActorName from '@/components/ActorName.vue'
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

type Member = components['schemas']['Member']

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const project = computed(() => String(route.params.project ?? ''))
const code = computed(() => String(route.params.bugId ?? ''))
const error = ref<unknown>(null)
const comment = ref('')
const assignTo = ref('')
const resolution = ref('fixed')
const duplicateOf = ref('')
const reason = ref('')
const showEdit = ref(false)
const showAssign = ref(false)
const showResolve = ref(false)
const showClose = ref(false)
const showReactivate = ref(false)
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

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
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

const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})
const { data: requirements } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirements', 'picker']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: { path: { project: project.value } },
      }),
    ),
})

const people = computed(() =>
  (members.value?.items ?? []).filter((item) => item.status === 'active'),
)

function allows(action: string) {
  return bug.value?.allowedActions?.includes(action) ?? false
}

function personValue(member: Member) {
  if (member.kind === 'agent' && member.agentId) return member.agentId
  return member.userId ?? ''
}

function party(value: string) {
  if (value.startsWith('agent:')) return { agentId: value.slice(6) }
  if (value.startsWith('user:')) return { userId: value.slice(5) }
  return {}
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

async function saveAssign() {
  if (!bug.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bugs/{bug}/assign', {
        params: { path: { project: project.value, bug: code.value } },
        body: { ...party(assignTo.value), rowVersion: bug.value.rowVersion },
      }),
    )
    showAssign.value = false
    succeeded(translate('done.assigned'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function saveResolve() {
  if (!bug.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bugs/{bug}/resolve', {
        params: { path: { project: project.value, bug: code.value } },
        body: {
          resolution: resolution.value,
          duplicateOf: resolution.value === 'duplicate' ? duplicateOf.value : undefined,
          rowVersion: bug.value.rowVersion,
        },
      }),
    )
    showResolve.value = false
    succeeded(translate('bug.resolved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function saveClose() {
  if (!bug.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bugs/{bug}/close', {
        params: { path: { project: project.value, bug: code.value } },
        body: { rowVersion: bug.value.rowVersion },
      }),
    )
    showClose.value = false
    succeeded(translate('done.closed'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function saveReactivate() {
  if (!bug.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bugs/{bug}/reactivate', {
        params: { path: { project: project.value, bug: code.value } },
        body: { reason: reason.value, rowVersion: bug.value.rowVersion },
      }),
    )
    showReactivate.value = false
    reason.value = ''
    succeeded(translate('bug.reactivated'))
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
        <Button v-if="allows('assign')" variant="ghost" @click="showAssign = true">{{
          t('bug.assign')
        }}</Button>
        <Button v-if="allows('resolve')" @click="showResolve = true">{{ t('bug.resolve') }}</Button>
        <Button v-if="allows('close')" @click="showClose = true">{{ t('bug.close') }}</Button>
        <Button v-if="allows('reactivate')" variant="ghost" @click="showReactivate = true">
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
        <template v-if="projectWritable(projectInfo?.status) && projectInfo?.myRole !== 'guest'">
          <Label for="bug-comment">
            {{ t('bug.comment') }}
            <textarea
              id="bug-comment"
              v-model="comment"
              rows="3"
              data-testid="comment-body"
              class="w-full rounded-lg border border-line px-3 py-2 text-sm"
            />
          </Label>
          <Button @click="sendComment">{{ t('bug.send') }}</Button>
        </template>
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
      <Select id="bug-requirement" v-model="edit.requirement" :aria-label="t('bug.requirement')">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }}
        </option>
      </Select>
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

  <Dialog :open="showAssign" :title="t('bug.assign')" @close="showAssign = false">
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <Label class="sr-only" for="assign-person">{{ t('bug.assign') }}</Label>
    <Select id="assign-person" v-model="assignTo" class="mt-3" data-testid="assign-person">
      <option value="">{{ t('states.notSet') }}</option>
      <option
        v-for="member in people"
        :key="member.id"
        :value="`${member.kind === 'agent' ? 'agent' : 'user'}:${personValue(member)}`"
      >
        {{ member.name }}
      </option>
    </Select>
    <template #footer>
      <Button variant="ghost" type="button" @click="showAssign = false">{{
        t('actions.cancel')
      }}</Button>
      <Button @click="saveAssign">{{ t('bug.assign') }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showResolve" :title="t('bug.resolve')" @close="showResolve = false">
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <Label class="sr-only" for="resolve-kind">{{ t('bug.resolve') }}</Label>
    <Select id="resolve-kind" v-model="resolution" class="mt-3" data-testid="resolve-kind">
      <option
        v-for="item in [
          'fixed',
          'wontfix',
          'duplicate',
          'by_design',
          'not_repro',
          'deferred',
          'external',
        ]"
        :key="item"
        :value="item"
      >
        {{ t(`bug.resolutionValue.${item}`) }}
      </option>
    </Select>
    <Label v-if="resolution === 'duplicate'" class="mt-3" for="bug-duplicate">
      {{ t('bug.duplicate') }}
      <Input id="bug-duplicate" v-model="duplicateOf" />
    </Label>
    <template #footer>
      <Button variant="ghost" type="button" @click="showResolve = false">{{
        t('actions.cancel')
      }}</Button>
      <Button @click="saveResolve">{{ t('bug.resolve') }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showClose" :title="t('bug.close')" @close="showClose = false">
    <p class="text-sm">{{ t('bug.closeHint') }}</p>
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <template #footer>
      <Button variant="danger" @click="saveClose">{{ t('bug.close') }}</Button>
      <Button variant="ghost" type="button" @click="showClose = false">{{
        t('actions.cancel')
      }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showReactivate" :title="t('bug.reactivate')" @close="showReactivate = false">
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <Label class="mt-3" for="reactivate-reason">
      {{ t('bug.reason') }}
      <Input id="reactivate-reason" v-model="reason" data-testid="reactivate-reason" />
    </Label>
    <template #footer>
      <Button variant="ghost" type="button" @click="showReactivate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button @click="saveReactivate">{{ t('bug.reactivate') }}</Button>
    </template>
  </Dialog>
</template>
