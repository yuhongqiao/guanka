<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'
import { sprintWithVersion } from '@/lib/sprintLabel'
import { succeeded } from '@/lib/toast'
import { PHASES, canWork, projectWritable } from '@/lib/phases'

const columns = ['not_started', 'in_progress', 'pending_review', 'passed'] as const

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const hint = ref('')
const showCreate = ref(false)
const freshId = ref('')
const showImport = ref(false)
const importText = ref('')
const preview = ref<ImportLine[]>([])
const dragging = ref('')
const completeID = ref('')
const evidence = ref('')
const pageSize = 20

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

const view = computed<'list' | 'board'>(() => (route.query.view === 'board' ? 'board' : 'list'))
// "all" is the address value for every version. It is not a version code.
const everyVersion = 'all'

function versionCode(value: string) {
  return value === everyVersion ? '' : value
}

const filters = computed(() => ({
  q: queryText(route.query.q),
  version: queryText(route.query.version),
  phase: queryText(route.query.phase),
  requirement: queryText(route.query.requirement),
  assignee: queryText(route.query.assignee),
  status: queryText(route.query.status),
  priority: queryText(route.query.priority),
  overdue: queryText(route.query.overdue),
  sprint: queryText(route.query.sprint),
  sort: queryText(route.query.sort),
  order: queryText(route.query.order) === 'desc' ? 'desc' : 'asc',
}))
const offset = computed(() => listOffset(route.query.offset))
const taskViews = computed(() => [
  { id: 'list', label: t('tasks.list') },
  { id: 'board', label: t('tasks.board') },
])
const filtered = computed(() =>
  [
    'q',
    'version',
    'phase',
    'requirement',
    'assignee',
    'status',
    'priority',
    'overdue',
    'sprint',
  ].some((key) => filters.value[key as keyof typeof filters.value] !== ''),
)

function setQuery(patch: Record<string, string | undefined>, resetOffset = true) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  if (resetOffset) delete next.offset
  void router.replace({ query: next })
}

function clearFilters() {
  setQuery({
    q: undefined,
    version: undefined,
    phase: undefined,
    requirement: undefined,
    assignee: undefined,
    status: undefined,
    priority: undefined,
    overdue: undefined,
    sprint: undefined,
  })
}

function toggleSort(key: string) {
  setQuery(nextSort(filters.value.sort, queryText(route.query.order), key))
}

function headerSort(key: string) {
  return ariaSort(filters.value.sort, queryText(route.query.order), key)
}

function setOffset(next: number) {
  setQuery({ offset: next > 0 ? String(next) : undefined }, false)
}
const draft = reactive({
  version: '',
  requirement: '',
  phase: 'development',
  name: '',
  doneWhen: '',
  assignee: '',
  priority: '3',
  estimate: '',
  due: '',
})

type ImportLine = {
  line: number
  ok: boolean
  reason?: string
  name: string
  requirement: string
  phase: string
}

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'tasks', route.query]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks', {
        params: {
          path: { project: project.value },
          query: {
            q: filters.value.q || undefined,
            version: filters.value.version || undefined,
            phase: filters.value.phase || undefined,
            requirement: filters.value.requirement || undefined,
            assignee: filters.value.assignee || undefined,
            status: filters.value.status || undefined,
            priority: filters.value.priority || undefined,
            overdue: filters.value.overdue || undefined,
            sprint: filters.value.sprint || undefined,
            sort: filters.value.sort || undefined,
            order: filters.value.sort ? filters.value.order : undefined,
            limit: String(view.value === 'board' ? 200 : pageSize),
            offset: offset.value ? String(offset.value) : undefined,
          },
        },
      }),
    ),
})
const { data: sprints } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints', { params: { path: { project: project.value } } }),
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
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const worker = computed(
  () => projectWritable(projectInfo.value?.status) && canWork(projectInfo.value?.myRole),
)
const items = computed(() => page.value?.items ?? [])
const pager = computed(() => pagerState(offset.value, page.value?.total, pageSize))
const people = computed(() =>
  (members.value?.items ?? []).filter((item) => item.status === 'active'),
)
const requirementOptions = computed(() => {
  const version = versionCode(filters.value.version)
  return (requirements.value?.items ?? []).filter((item) => !version || item.version === version)
})
const canCommit = computed(() => preview.value.length > 0 && preview.value.every((line) => line.ok))

watch(
  versions,
  (value) => {
    if (queryText(route.query.version) || !value?.items?.length) return
    const open = value.items.find((item) => item.status !== 'closed')
    if (open) setQuery({ version: open.code }, false)
  },
  { immediate: true },
)

function hours(value?: number) {
  return value == null ? '—' : String(value)
}

function reasonText(code: string) {
  const specific = String(t(`tasks.reasons.${code}`))
  if (specific !== `tasks.reasons.${code}`) return specific
  const generic = String(t(`errors.${code}`))
  if (generic !== `errors.${code}`) return generic
  return code
}

function columnItems(status: string) {
  return items.value.filter((item) => item.status === status)
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

function openCreate() {
  draft.version = versionCode(filters.value.version)
  draft.requirement = ''
  draft.name = ''
  draft.doneWhen = ''
  draft.assignee = ''
  draft.priority = '3'
  draft.estimate = ''
  draft.due = ''
  showCreate.value = true
}

function taskBody() {
  const body: {
    phase: string
    name: string
    doneWhen?: string
    priority?: number
    dueOn?: string
    estimateHours?: number
    assigneeUserId?: string
    assigneeAgentId?: string
  } = {
    phase: draft.phase,
    name: draft.name,
    priority: Number(draft.priority || 3),
  }
  if (draft.doneWhen) body.doneWhen = draft.doneWhen
  if (draft.due) body.dueOn = draft.due
  if (draft.estimate) body.estimateHours = Number(draft.estimate)
  if (draft.assignee.startsWith('user:')) body.assigneeUserId = draft.assignee.slice(5)
  if (draft.assignee.startsWith('agent:')) body.assigneeAgentId = draft.assignee.slice(6)
  return body
}

async function createTask() {
  error.value = null
  try {
    const body = taskBody()
    const created = draft.requirement
      ? await call(
          api.POST('/api/projects/{project}/requirements/{req}/tasks', {
            params: { path: { project: project.value, req: draft.requirement } },
            body,
          }),
        )
      : await call(
          api.POST('/api/projects/{project}/versions/{version}/tasks', {
            params: { path: { project: project.value, version: draft.version } },
            body,
          }),
        )
    freshId.value = created.id
    showCreate.value = false
    succeeded(translate('tasks.created'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function download() {
  error.value = null
  try {
    const file = await call(
      api.GET('/api/projects/{project}/tasks-export', {
        params: {
          path: { project: project.value },
          query: {
            q: filters.value.q || undefined,
            version: filters.value.version || undefined,
            phase: filters.value.phase || undefined,
            requirement: filters.value.requirement || undefined,
            assignee: filters.value.assignee || undefined,
            status: filters.value.status || undefined,
            priority: filters.value.priority || undefined,
            overdue: filters.value.overdue || undefined,
            sprint: filters.value.sprint || undefined,
            sort: filters.value.sort || undefined,
            order: filters.value.sort ? filters.value.order : undefined,
          },
        },
      }),
    )
    const blob = new Blob([file.body], { type: 'text/csv;charset=utf-8' })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = file.filename
    link.click()
    URL.revokeObjectURL(link.href)
  } catch (err) {
    error.value = err
  }
}

async function readFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  importText.value = await file.text()
}

async function runImport(commit: boolean) {
  error.value = null
  try {
    const result = await call(
      api.POST(
        commit
          ? '/api/projects/{project}/task-imports/commit'
          : '/api/projects/{project}/task-imports',
        {
          params: { path: { project: project.value } },
          body: { version: versionCode(filters.value.version), text: importText.value },
        },
      ),
    )
    preview.value = result.lines
    if (commit) {
      showImport.value = false
      preview.value = []
      importText.value = ''
      succeeded(translate('tasks.imported'))
      await refresh()
    }
  } catch (err) {
    error.value = err
  }
}

function dragStart(event: DragEvent, id: string) {
  dragging.value = id
  hint.value = ''
  event.dataTransfer?.setData('text/plain', id)
}

async function drop(status: string) {
  const task = items.value.find((item) => item.id === dragging.value)
  dragging.value = ''
  if (!task || task.status === status) return
  if (status === 'passed') {
    hint.value = String(t('tasks.noAccept'))
    return
  }
  if (status === 'pending_review') {
    if (task.status !== 'in_progress') {
      hint.value = String(t('tasks.cannotDrop'))
      return
    }
    completeID.value = task.id
    evidence.value = ''
    return
  }
  if (status === 'in_progress' && task.status === 'not_started') {
    await act(task.id, 'claim')
    return
  }
  if (status === 'not_started' && task.status === 'in_progress') {
    await act(task.id, 'release')
    return
  }
  hint.value = String(t('tasks.cannotDrop'))
}

async function act(id: string, action: 'claim' | 'release' | 'complete') {
  error.value = null
  try {
    if (action === 'claim') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else if (action === 'release') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/release', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/complete', {
          params: { path: { project: project.value, taskId: id } },
          body: { evidence: evidence.value },
        }),
      )
      completeID.value = ''
    }
    succeeded(
      translate(
        action === 'claim'
          ? 'done.claimed'
          : action === 'release'
            ? 'done.released'
            : 'done.completed',
      ),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage
    :title="t('tasks.title')"
    :total="page?.total"
    :views="taskViews"
    :view="view"
    @update:view="setQuery({ view: $event === 'board' ? 'board' : undefined })"
  >
    <template #actions>
      <Button variant="ghost" @click="download">{{ t('tasks.export') }}</Button>
      <Button v-if="worker" variant="ghost" @click="showImport = true">{{
        t('tasks.import')
      }}</Button>
      <Button v-if="worker" @click="openCreate">{{ t('tasks.create') }}</Button>
    </template>
    <template #filters>
      <FilterBar :clearable="filtered" @clear="clearFilters">
        <SearchField
          :model-value="filters.q"
          :label="t('tasks.search')"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="filters.sprint"
          name="sprint"
          @update:model-value="setQuery({ sprint: $event || undefined })"
        >
          <option value="">{{ t('tasks.allSprint') }}</option>
          <option value="current">{{ t('tasks.currentSprint') }}</option>
          <option value="none">{{ t('tasks.unscheduled') }}</option>
          <option v-for="item in sprints?.items ?? []" :key="item.id" :value="item.id">
            {{ sprintWithVersion(item.version, item.code, item.name) }}
          </option>
        </Select>
        <Select
          :model-value="filters.version"
          name="version"
          @update:model-value="setQuery({ version: $event || undefined })"
        >
          <option :value="everyVersion">{{ t('tasks.allVersion') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Select
          :model-value="filters.phase"
          name="phase"
          @update:model-value="setQuery({ phase: $event || undefined })"
        >
          <option value="">{{ t('tasks.allPhase') }}</option>
          <option v-for="phase in PHASES" :key="phase" :value="phase">
            {{ t(`phase.${phase}`) }}
          </option>
        </Select>
        <template #more>
          <Select
            :model-value="filters.requirement"
            name="requirement"
            @update:model-value="setQuery({ requirement: $event || undefined })"
          >
            <option value="">{{ t('tasks.allRequirement') }}</option>
            <option value="none">{{ t('tasks.versionTasks') }}</option>
            <option v-for="item in requirementOptions" :key="item.id" :value="item.code">
              {{ item.code }} {{ item.name }}
            </option>
          </Select>
          <Select
            :model-value="filters.assignee"
            name="assignee"
            @update:model-value="setQuery({ assignee: $event || undefined })"
          >
            <option value="">{{ t('tasks.allAssignee') }}</option>
            <option value="me">{{ t('tasks.mine') }}</option>
            <option
              v-for="member in people"
              :key="member.id"
              :value="member.kind === 'agent' ? member.agentId : member.userId"
            >
              {{ member.name }}
            </option>
          </Select>
          <Select
            :model-value="filters.status"
            name="status"
            @update:model-value="setQuery({ status: $event || undefined })"
          >
            <option value="">{{ t('tasks.allStatus') }}</option>
            <option
              v-for="status in [
                'not_started',
                'in_progress',
                'pending_review',
                'passed',
                'cancelled',
              ]"
              :key="status"
              :value="status"
            >
              {{ t(`taskStatus.${status}`) }}
            </option>
          </Select>
          <Select
            :model-value="filters.priority"
            name="priority"
            @update:model-value="setQuery({ priority: $event || undefined })"
          >
            <option value="">{{ t('tasks.allPriority') }}</option>
            <option v-for="n in [1, 2, 3, 4]" :key="n" :value="String(n)">{{ n }}</option>
          </Select>
          <Select
            :model-value="filters.overdue"
            name="overdue"
            @update:model-value="setQuery({ overdue: $event || undefined })"
          >
            <option value="">{{ t('tasks.allOverdue') }}</option>
            <option value="true">{{ t('tasks.onlyOverdue') }}</option>
          </Select>
        </template>
      </FilterBar>
    </template>
    <Alert v-if="hint">{{ hint }}</Alert>
    <Alert v-if="error && !showCreate && !showImport && completeID === ''">{{
      plainError(translate, error)
    }}</Alert>
    <p v-if="view === 'board' && !versionCode(filters.version)" class="text-sm text-muted">
      {{ t('tasks.pickVersion') }}
    </p>
    <AsyncState :pending="isPending" :error="loadError" :empty="false" @retry="refetch()">
      <EmptyState v-if="view === 'list' && items.length === 0">
        <p>{{ projectWritable(projectInfo?.status) ? t('tasks.empty') : t('tasks.emptyQuiet') }}</p>
        <Button v-if="worker" @click="openCreate">{{ t('tasks.create') }}</Button>
      </EmptyState>
      <div v-else-if="view === 'list'" class="overflow-x-auto rounded-lg border bg-white">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <SortHeader
                data-primary
                class="primary"
                :order="headerSort('ref')"
                @sort="toggleSort('ref')"
              >
                {{ t('tasks.name') }}
              </SortHeader>
              <th class="fit p-2">{{ t('tasks.requirement') }}</th>
              <th class="fit p-2">{{ t('tasks.phase') }}</th>
              <th class="fit p-2">{{ t('tasks.assignee') }}</th>
              <SortHeader class="fit" :order="headerSort('status')" @sort="toggleSort('status')">
                {{ t('tasks.status') }}
              </SortHeader>
              <SortHeader
                class="fit"
                :order="headerSort('priority')"
                @sort="toggleSort('priority')"
              >
                {{ t('tasks.priority') }}
              </SortHeader>
              <SortHeader class="fit" :order="headerSort('due')" @sort="toggleSort('due')">
                {{ t('tasks.due') }}
              </SortHeader>
              <th class="fit p-2">{{ t('tasks.estimate') }}</th>
              <th class="fit p-2">{{ t('tasks.spent') }}</th>
              <th class="fit p-2">{{ t('tasks.remaining') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="task in items"
              :key="task.id"
              class="border-b"
              :class="{ 'row-fresh': task.id === freshId }"
            >
              <td class="primary p-2">
                <span class="flex min-w-0 items-center gap-2">
                  <RouterLink
                    class="cell-clip min-w-0 underline"
                    :title="`${task.code} ${task.name}`"
                    :to="`/projects/${project}/tasks/${task.id}`"
                  >
                    <span class="cell-fit">{{ task.code }}</span>{{ ` ${task.name}` }}
                  </RouterLink>
                  <span v-if="task.overdue" class="cell-fit shrink-0 text-danger">{{
                    t('tasks.overdue')
                  }}</span>
                </span>
              </td>
              <td class="fit p-2">{{ task.requirement || task.version }}</td>
              <td class="fit p-2">{{ t(`phase.${task.phase}`) }}</td>
              <td class="fit p-2">
                <ActorName
                  v-if="task.assigneeName"
                  :name="task.assigneeName"
                  :kind="task.assigneeKind"
                  :owner="task.assigneeOwner"
                />
                <template v-else>{{ t('tasks.unassigned') }}</template>
              </td>
              <td class="fit p-2">
                <span class="status" :data-status="task.status">
                  <StatusIcon :status="task.status" />
                  {{ t(`taskStatus.${task.status}`) }}
                </span>
              </td>
              <td class="fit p-2">{{ task.priority }}</td>
              <td class="fit p-2">{{ task.dueOn || '—' }}</td>
              <td class="fit p-2">{{ hours(task.estimateHours) }}</td>
              <td class="fit p-2">{{ hours(task.spentHours) }}</td>
              <td class="fit p-2">{{ hours(task.remainingHours) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="grid gap-3 md:grid-cols-4">
        <section
          v-for="status in columns"
          :key="status"
          class="min-h-48 rounded-lg border border-line bg-canvas p-2"
          @dragover.prevent
          @drop.prevent="drop(status)"
        >
          <h2 class="mb-2 text-sm font-medium">{{ t(`taskStatus.${status}`) }}</h2>
          <article
            v-for="task in columnItems(status)"
            :key="task.id"
            class="mb-2 cursor-grab rounded-lg border bg-white p-2 text-sm"
            :class="{ 'is-dragging': dragging === task.id, 'row-fresh': task.id === freshId }"
            :draggable="status !== 'passed'"
            @dragstart="dragStart($event, task.id)"
          >
            <RouterLink class="underline" :to="`/projects/${project}/tasks/${task.id}`">
              {{ task.code }} {{ task.name }}
            </RouterLink>
            <p class="text-muted">
              <ActorName
                v-if="task.assigneeName"
                :name="task.assigneeName"
                :kind="task.assigneeKind"
                :owner="task.assigneeOwner"
              />
              <template v-else>{{ t('tasks.unassigned') }}</template>
              <template v-if="task.dueOn"> · {{ task.dueOn }}</template>
            </p>
            <p v-if="task.overdue" class="text-danger">{{ t('tasks.overdue') }}</p>
          </article>
        </section>
      </div>
    </AsyncState>
    <template v-if="view === 'list' && pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="page?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
  </ListPage>

  <Dialog :open="showCreate" :title="t('tasks.create')" @close="showCreate = false">
    <form id="create-task" class="grid gap-3" @submit.prevent="createTask">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="task-version">{{ t('tasks.version') }}</Label>
      <Select id="task-version" v-model="draft.version">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }}
        </option>
      </Select>
      <Label for="task-req">{{ t('tasks.requirement') }}</Label>
      <Select id="task-req" v-model="draft.requirement">
        <option value="">{{ t('tasks.versionTasks') }}</option>
        <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }} {{ item.name }}
        </option>
      </Select>
      <Label for="task-phase">{{ t('tasks.phase') }}</Label>
      <Select id="task-phase" v-model="draft.phase">
        <option v-for="phase in PHASES" :key="phase" :value="phase">
          {{ t(`phase.${phase}`) }}
        </option>
      </Select>
      <Label for="task-name">{{ t('tasks.name') }}</Label>
      <Input id="task-name" v-model="draft.name" required />
      <Label for="task-done">{{ t('tasks.doneWhen') }}</Label>
      <Input id="task-done" v-model="draft.doneWhen" />
      <Label for="task-who">{{ t('tasks.assignee') }}</Label>
      <Select id="task-who" v-model="draft.assignee">
        <option value="">{{ t('states.notSet') }}</option>
        <option
          v-for="member in people"
          :key="member.id"
          :value="member.kind === 'agent' ? `agent:${member.agentId}` : `user:${member.userId}`"
        >
          {{ member.name }}
        </option>
      </Select>
      <Label for="task-priority">{{ t('tasks.priority') }}</Label>
      <Select id="task-priority" v-model="draft.priority">
        <option v-for="n in [1, 2, 3, 4]" :key="n" :value="String(n)">{{ n }}</option>
      </Select>
      <Label for="task-estimate">{{ t('tasks.estimate') }}</Label>
      <Input id="task-estimate" v-model="draft.estimate" />
      <Label for="task-due">{{ t('tasks.due') }}</Label>
      <Input id="task-due" v-model="draft.due" type="date" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="create-task" :disabled="!draft.requirement && !draft.version">{{
        t('tasks.create')
      }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showImport" :title="t('tasks.import')" @close="showImport = false">
    <form class="grid gap-3" @submit.prevent="runImport(false)">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="task-import">{{ t('tasks.columns') }}</Label>
      <Textarea id="task-import" v-model="importText" rows="6" :placeholder="t('tasks.paste')" />
      <Label for="task-import-file">{{ t('tasks.paste') }}</Label>
      <input
        id="task-import-file"
        type="file"
        accept=".csv,text/csv,text/plain"
        @change="readFile"
      />
    </form>
    <ul v-if="preview.length" class="mt-4 space-y-1 text-sm">
      <li v-for="line in preview" :key="line.line">
        {{ t('tasks.line', { line: line.line }) }} {{ line.name }} —
        {{ line.ok ? t('tasks.importOk') : reasonText(line.reason || '') }}
      </li>
    </ul>
    <template #footer>
      <Button variant="ghost" type="button" @click="showImport = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="button" variant="ghost" @click="runImport(false)">{{
        t('tasks.preview')
      }}</Button>
      <Button type="button" :disabled="!canCommit" @click="runImport(true)">{{
        t('tasks.confirm')
      }}</Button>
    </template>
  </Dialog>

  <Dialog :open="completeID !== ''" :title="t('tasks.evidenceTitle')" @close="completeID = ''">
    <form id="task-evidence" class="grid gap-3" @submit.prevent="act(completeID, 'complete')">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Textarea v-model="evidence" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="completeID = ''">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="task-evidence">{{ t('actions.complete') }}</Button>
    </template>
  </Dialog>
</template>
