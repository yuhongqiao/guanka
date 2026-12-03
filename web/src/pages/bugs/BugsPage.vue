<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import type { components } from '@/api/schema'
import ActorName from '@/components/ActorName.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'
import { projectWritable } from '@/lib/phases'
import { succeeded } from '@/lib/toast'

type Bug = components['schemas']['Bug']
type Member = components['schemas']['Member']

const pageSize = 20
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const queryClient = useQueryClient()
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const searchText = ref(queryText(route.query.q))
const showCreate = ref(false)
const showAssign = ref(false)
const showResolve = ref(false)
const created = ref<Bug | null>(null)
const staged = ref<File[]>([])
const pickedCodes = ref<string[]>([])
const assignTo = ref('')
const resolution = ref('fixed')
const duplicateOf = ref('')
const form = reactive({
  title: '',
  steps: '',
  severity: '3',
  priority: '3',
  kind: 'code',
  version: '',
  requirement: '',
  task: '',
  assignee: '',
  dueOn: '',
})

const pageNo = computed(() => {
  const value = Number(route.query.page)
  return Number.isInteger(value) && value > 0 ? value : 1
})

const listQuery = computed(() => ({
  search: queryText(route.query.q) || undefined,
  status: queryText(route.query.status) || undefined,
  severity: queryText(route.query.severity) || undefined,
  priority: queryText(route.query.priority) || undefined,
  kind: queryText(route.query.kind) || undefined,
  assignee: queryText(route.query.assignee) || undefined,
  reporter: queryText(route.query.reporter) || undefined,
  version: queryText(route.query.version) || undefined,
  requirement: queryText(route.query.requirement) || undefined,
  sort: queryText(route.query.sort) || 'number',
  order: queryText(route.query.order) || 'desc',
  open: route.query.open === '1' ? 'true' : undefined,
  limit: String(pageSize),
  offset: String((pageNo.value - 1) * pageSize),
}))

const {
  data: list,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'bugs', 'list', listQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/bugs', {
        params: { path: { project: project.value }, query: listQuery.value },
      }),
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
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const canCreate = computed(() => projectWritable(projectInfo.value?.status))
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const people = computed(() =>
  (members.value?.items ?? []).filter((item) => item.status === 'active'),
)
const rows = computed(() => list.value?.items ?? [])
const pickedItems = computed(() =>
  rows.value
    .filter((bug) => pickedCodes.value.includes(bug.code))
    .map((bug) => ({ code: bug.code, rowVersion: bug.rowVersion })),
)
const hasNext = computed(() => pageNo.value * pageSize < (list.value?.total ?? 0))

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

function setQuery(patch: Record<string, string | undefined>, resetPage = true) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  if (resetPage) delete next.page
  void router.replace({ query: next })
}

function shortcut(name: string) {
  if (name !== 'all' && name !== 'mine' && name !== 'reported' && name !== 'open') return
  if (name === 'all') {
    setQuery({
      q: undefined,
      assignee: undefined,
      reporter: undefined,
      open: undefined,
      status: undefined,
      severity: undefined,
      priority: undefined,
      kind: undefined,
      version: undefined,
      requirement: undefined,
    })
    searchText.value = ''
    return
  }
  setQuery({
    assignee: name === 'mine' ? 'me' : undefined,
    reporter: name === 'reported' ? 'me' : undefined,
    open: name === 'open' ? '1' : undefined,
  })
}

function shortcutOn(name: string) {
  const assignee = queryText(route.query.assignee)
  const reporter = queryText(route.query.reporter)
  const open = route.query.open === '1'
  if (name === 'mine') return assignee === 'me' && reporter === '' && !open
  if (name === 'reported') return reporter === 'me' && assignee === '' && !open
  if (name === 'open') return open && assignee === '' && reporter === ''
  return assignee === '' && reporter === '' && !open && queryText(route.query.status) === ''
}

const bugViews = computed(() =>
  (['all', 'mine', 'reported', 'open'] as const).map((id) => ({ id, label: t(`bugs.${id}`) })),
)
const viewId = computed(() => {
  for (const name of ['mine', 'reported', 'open', 'all'] as const) {
    if (shortcutOn(name)) return name
  }
  return ''
})
const hasChips = computed(
  () =>
    queryText(route.query.status) !== '' ||
    queryText(route.query.severity) !== '' ||
    queryText(route.query.assignee) !== '',
)
const filtered = computed(
  () =>
    route.query.open === '1' ||
    [
      'q',
      'status',
      'severity',
      'priority',
      'kind',
      'assignee',
      'reporter',
      'version',
      'requirement',
    ].some((key) => queryText(route.query[key]) !== ''),
)

function clearBugFilters() {
  searchText.value = ''
  setQuery({
    q: undefined,
    status: undefined,
    severity: undefined,
    priority: undefined,
    kind: undefined,
    assignee: undefined,
    version: undefined,
    requirement: undefined,
  })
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

function toggle(code: string, on: boolean) {
  pickedCodes.value = on
    ? [...pickedCodes.value, code]
    : pickedCodes.value.filter((item) => item !== code)
}

function go(delta: number) {
  const next = pageNo.value + delta
  if (next < 1 || (delta > 0 && !hasNext.value)) return
  setQuery({ page: next <= 1 ? undefined : String(next) }, false)
}

function openCreate() {
  error.value = null
  created.value = null
  staged.value = []
  Object.assign(form, {
    title: '',
    steps: '',
    severity: '3',
    priority: '3',
    kind: 'code',
    version: '',
    requirement: '',
    task: '',
    assignee: '',
    dueOn: '',
  })
  showCreate.value = true
}

function onPaste(event: ClipboardEvent) {
  if (!showCreate.value || created.value) return
  const file = event.clipboardData?.files?.[0]
  if (!file) return
  event.preventDefault()
  staged.value = [...staged.value, file]
}

onMounted(() => window.addEventListener('paste', onPaste))
onUnmounted(() => window.removeEventListener('paste', onPaste))

async function uploadFile(objectId: string, file: File) {
  const body = new FormData()
  body.set('objectType', 'bug')
  body.set('objectId', objectId)
  body.set('file', file)
  const response = await fetch(`/api/projects/${project.value}/attachments`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'X-Guanka-Upload': '1' },
    body,
  })
  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as {
      error?: { code?: string; message?: string }
    } | null
    throw new ApiError(
      response.status,
      payload?.error?.code ?? 'UNKNOWN',
      payload?.error?.message ?? response.statusText,
    )
  }
}

async function saveBug() {
  error.value = null
  try {
    const bug = await call(
      api.POST('/api/projects/{project}/bugs', {
        params: { path: { project: project.value } },
        body: {
          title: form.title,
          steps: form.steps,
          severity: Number(form.severity),
          priority: Number(form.priority),
          kind: form.kind,
          version: form.version,
          requirement: form.requirement,
          task: form.task,
          dueOn: form.dueOn,
          ...party(form.assignee),
        },
      }),
    )
    created.value = bug
    for (const file of staged.value) await uploadFile(bug.id, file)
    staged.value = []
    await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'bugs'] })
    await queryClient.invalidateQueries({
      queryKey: ['attachments', project.value, 'bug', bug.id],
    })
    succeeded(translate('actions.saved'))
  } catch (err) {
    error.value = err
  }
}

async function download() {
  error.value = null
  try {
    const file = await call(
      api.GET('/api/projects/{project}/bugs-export', {
        params: { path: { project: project.value }, query: listQuery.value },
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

async function runAssign() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bug-batches/assign', {
        params: { path: { project: project.value } },
        body: { items: pickedItems.value, ...party(assignTo.value) },
      }),
    )
    pickedCodes.value = []
    showAssign.value = false
    succeeded(translate('actions.saved'))
    await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'bugs'] })
  } catch (err) {
    error.value = err
  }
}

async function runResolve() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/bug-batches/resolve', {
        params: { path: { project: project.value } },
        body: {
          items: pickedItems.value,
          resolution: resolution.value,
          duplicateOf: resolution.value === 'duplicate' ? duplicateOf.value : undefined,
        },
      }),
    )
    pickedCodes.value = []
    showResolve.value = false
    succeeded(translate('actions.saved'))
    await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'bugs'] })
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage
    :title="t('bugs.title')"
    :total="list?.total"
    :views="bugViews"
    :view="viewId"
    @update:view="shortcut"
  >
    <template #actions>
      <Button variant="ghost" @click="download">{{ t('bugs.export') }}</Button>
      <Button v-if="canCreate" @click="openCreate">{{ t('bugs.create') }}</Button>
    </template>
    <template #filters>
      <form @submit.prevent="setQuery({ q: searchText })">
        <FilterBar :clearable="filtered" @clear="clearBugFilters">
          <Input v-model="searchText" data-testid="bug-search" :aria-label="t('bugs.search')" />
          <Select
            :model-value="queryText(route.query.status)"
            data-testid="filter-status"
            :aria-label="t('bugs.status')"
            @update:model-value="setQuery({ status: $event || undefined })"
          >
            <option value="">{{ t('bugs.allStatus') }}</option>
            <option value="active">{{ t('bugs.statusValue.active') }}</option>
            <option value="resolved">{{ t('bugs.statusValue.resolved') }}</option>
            <option value="closed">{{ t('bugs.statusValue.closed') }}</option>
          </Select>
          <Select
            :model-value="queryText(route.query.severity)"
            data-testid="filter-severity"
            :aria-label="t('bugs.severity')"
            @update:model-value="setQuery({ severity: $event || undefined })"
          >
            <option value="">{{ t('bugs.allSeverity') }}</option>
            <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
              {{ t(`bugs.severityLevel.${level}`) }}
            </option>
          </Select>
          <template #more>
            <div class="grid gap-2">
              <Select
                :model-value="queryText(route.query.assignee)"
                :aria-label="t('bugs.assignee')"
                @update:model-value="setQuery({ assignee: $event || undefined })"
              >
                <option value="">{{ t('bugs.allAssignee') }}</option>
                <option value="me">{{ t('bugs.mine') }}</option>
                <option v-for="member in people" :key="member.id" :value="personValue(member)">
                  {{ member.name }}
                </option>
              </Select>
              <Select
                :model-value="queryText(route.query.priority)"
                :aria-label="t('bugs.priority')"
                @update:model-value="setQuery({ priority: $event || undefined })"
              >
                <option value="">{{ t('bugs.allPriority') }}</option>
                <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
                  {{ level }}
                </option>
              </Select>
              <Select
                :model-value="queryText(route.query.kind)"
                :aria-label="t('bugs.kind')"
                @update:model-value="setQuery({ kind: $event || undefined })"
              >
                <option value="">{{ t('bugs.allKind') }}</option>
                <option
                  v-for="kind in ['code', 'design', 'config', 'performance', 'security', 'other']"
                  :key="kind"
                  :value="kind"
                >
                  {{ t(`bugs.kindValue.${kind}`) }}
                </option>
              </Select>
              <Select
                :model-value="queryText(route.query.version)"
                :aria-label="t('bugs.version')"
                @update:model-value="setQuery({ version: $event || undefined })"
              >
                <option value="">{{ t('bugs.allVersion') }}</option>
                <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
                  {{ item.code }}
                </option>
              </Select>
              <Select
                :model-value="queryText(route.query.requirement)"
                :aria-label="t('bugs.requirement')"
                @update:model-value="setQuery({ requirement: $event || undefined })"
              >
                <option value="">{{ t('bugs.allRequirement') }}</option>
                <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
                  {{ item.code }}
                </option>
              </Select>
              <Select
                :model-value="queryText(route.query.sort) || 'number'"
                :aria-label="t('bugs.sort')"
                @update:model-value="setQuery({ sort: $event === 'number' ? undefined : $event })"
              >
                <option
                  v-for="item in ['number', 'severity', 'priority', 'updated']"
                  :key="item"
                  :value="item"
                >
                  {{ t(`bugs.sortValue.${item}`) }}
                </option>
              </Select>
              <Button
                variant="ghost"
                @click="setQuery({ order: route.query.order === 'asc' ? 'desc' : 'asc' })"
              >
                {{ route.query.order === 'asc' ? '↑' : '↓' }}
              </Button>
            </div>
          </template>
        </FilterBar>
      </form>
    </template>
    <template v-if="hasChips" #chips>
      <button
        v-if="queryText(route.query.status)"
        type="button"
        class="chip"
        @click="setQuery({ status: undefined })"
      >
        {{ t('bugs.status') }}={{ t(`bugs.statusValue.${queryText(route.query.status)}`) }} ✕
      </button>
      <button
        v-if="queryText(route.query.severity)"
        type="button"
        class="chip"
        @click="setQuery({ severity: undefined })"
      >
        {{ t('bugs.severity') }}={{ queryText(route.query.severity) }} ✕
      </button>
      <button
        v-if="queryText(route.query.assignee)"
        type="button"
        class="chip"
        @click="setQuery({ assignee: undefined })"
      >
        {{ t('bugs.assignee') }}={{ queryText(route.query.assignee) }} ✕
      </button>
    </template>
    <template v-if="canCreate && pickedItems.length" #batch>
      <span class="text-sm">{{ t('bugs.selected', { count: pickedItems.length }) }}</span>
      <Button variant="ghost" @click="showAssign = true">{{ t('bugs.batchAssign') }}</Button>
      <Button variant="ghost" @click="showResolve = true">{{ t('bugs.batchResolve') }}</Button>
    </template>
    <Alert v-if="error && !showCreate && !showAssign && !showResolve">{{
      errorText(translate, error)
    }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="rows.length === 0">
        <p>
          {{
            filtered
              ? t('bugs.noMatch')
              : projectWritable(projectInfo?.status)
                ? t('bugs.empty')
                : t('bugs.emptyQuiet')
          }}
        </p>
        <Button v-if="canCreate && !filtered" @click="openCreate">{{ t('bugs.create') }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto" data-testid="bug-list">
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2"></th>
              <th class="p-2">{{ t('bugs.code') }}</th>
              <th class="p-2">{{ t('bugs.name') }}</th>
              <th class="p-2">{{ t('bugs.severity') }}</th>
              <th class="p-2">{{ t('bugs.priority') }}</th>
              <th class="p-2">{{ t('bugs.status') }}</th>
              <th class="p-2">{{ t('bugs.assignee') }}</th>
              <th class="p-2">{{ t('bugs.reporter') }}</th>
              <th class="p-2">{{ t('bugs.requirement') }}</th>
              <th class="p-2">{{ t('bugs.updated') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in rows"
              :key="item.id"
              class="border-b"
              :class="{ 'row-fresh': item.id === created?.id }"
            >
              <td class="p-2">
                <input
                  type="checkbox"
                  :checked="pickedCodes.includes(item.code)"
                  :aria-label="item.code"
                  @change="toggle(item.code, ($event.target as HTMLInputElement).checked)"
                />
              </td>
              <td class="whitespace-nowrap p-2">
                <RouterLink class="underline" :to="`/projects/${project}/bugs/${item.code}`">{{
                  item.code
                }}</RouterLink>
              </td>
              <td class="p-2">
                <span class="cell-clip" :title="item.title">{{ item.title }}</span>
              </td>
              <td class="p-2">
                <span class="sev" :class="`sev-${item.severity}`">{{ item.severity }}</span>
                {{ t(`bugs.severityLevel.${item.severity}`) }}
              </td>
              <td class="p-2">{{ item.priority }}</td>
              <td class="p-2">
                <span class="status" :data-status="item.status">
                  <StatusIcon :status="item.status" />
                  {{ t(`bugs.statusValue.${item.status}`) }}
                </span>
              </td>
              <td class="p-2">
                <ActorName
                  v-if="item.assigneeName"
                  :name="item.assigneeName"
                  :kind="item.assigneeKind"
                  :owner="item.assigneeOwner"
                />
              </td>
              <td class="p-2">
                <ActorName
                  v-if="item.reporterName"
                  :name="item.reporterName"
                  :kind="item.reporterKind"
                  :owner="item.reporterOwner"
                />
              </td>
              <td class="p-2">
                <RouterLink
                  v-if="item.requirement"
                  class="underline"
                  :to="`/projects/${project}/requirements/${item.requirement}`"
                >
                  {{ item.requirement }}
                </RouterLink>
              </td>
              <td class="p-2 whitespace-nowrap">
                {{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <template #pager>
      <span>{{ t('nav.total', { count: list?.total ?? 0 }) }}</span>
      <Button variant="ghost" @click="go(-1)">{{ t('bugs.prev') }}</Button>
      <span>{{ t('bugs.page', { page: pageNo }) }}</span>
      <Button variant="ghost" @click="go(1)">{{ t('bugs.next') }}</Button>
    </template>
  </ListPage>

  <Sheet :open="showCreate" :title="t('bugs.create')" @close="showCreate = false">
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <p v-if="created" class="mt-3 text-sm" role="status">{{ t('bugs.saved') }}</p>
    <RouterLink
      v-if="created"
      class="mt-2 inline-block text-sm underline"
      :to="`/projects/${project}/bugs/${created.code}`"
    >
      {{ created.code }} {{ t('bugs.openDetail') }}
    </RouterLink>
    <form v-if="!created" id="bug-form" class="mt-4 space-y-3" @submit.prevent="saveBug">
      <Label for="bug-title">
        {{ t('bugs.name') }}
        <Input id="bug-title" v-model="form.title" data-testid="bug-title" />
      </Label>
      <Label for="bug-steps">
        {{ t('bugs.steps') }}
        <textarea
          id="bug-steps"
          v-model="form.steps"
          rows="6"
          class="w-full rounded-lg border border-line px-3 py-2 text-sm"
        />
      </Label>
      <p class="text-sm text-muted">{{ t('bugs.pasteHint') }}</p>
      <ul v-if="staged.length" class="text-sm">
        <li v-for="file in staged" :key="file.name">{{ file.name }}</li>
      </ul>
      <div class="flex flex-wrap gap-2">
        <Select id="bug-severity" v-model="form.severity" :aria-label="t('bugs.severity')">
          <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            {{ t(`bugs.severityLevel.${level}`) }}
          </option>
        </Select>
        <Select id="bug-priority" v-model="form.priority" :aria-label="t('bugs.priority')">
          <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            {{ level }}
          </option>
        </Select>
        <Select id="bug-kind" v-model="form.kind" :aria-label="t('bugs.kind')">
          <option
            v-for="kind in ['code', 'design', 'config', 'performance', 'security', 'other']"
            :key="kind"
            :value="kind"
          >
            {{ t(`bugs.kindValue.${kind}`) }}
          </option>
        </Select>
      </div>
      <Label for="bug-version">
        {{ t('bugs.version') }}
        <Select id="bug-version" v-model="form.version">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
      </Label>
      <Label for="bug-requirement">
        {{ t('bugs.requirement') }}
        <Select id="bug-requirement" v-model="form.requirement">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
      </Label>
      <Label for="bug-task">
        {{ t('bugs.task') }}
        <Input id="bug-task" v-model="form.task" />
      </Label>
      <Label for="bug-assignee">
        {{ t('bugs.assignee') }}
        <Select id="bug-assignee" v-model="form.assignee">
          <option value="">{{ t('states.notSet') }}</option>
          <option
            v-for="member in people"
            :key="member.id"
            :value="`${member.kind === 'agent' ? 'agent' : 'user'}:${personValue(member)}`"
          >
            {{ member.name }}
          </option>
        </Select>
      </Label>
      <Label for="bug-due">
        {{ t('bugs.due') }}
        <Input id="bug-due" v-model="form.dueOn" type="date" />
      </Label>
    </form>
    <div v-if="created" class="mt-4">
      <AttachmentList :project="project" object-type="bug" :object-id="created.id" />
    </div>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button v-if="!created" type="submit" form="bug-form" data-testid="bug-save">{{
        t('bugs.save')
      }}</Button>
    </template>
  </Sheet>

  <Dialog :open="showAssign" :title="t('bugs.batchAssign')" @close="showAssign = false">
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <Label class="sr-only" for="assign-person">{{ t('bugs.assignee') }}</Label>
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
      <Button @click="runAssign">{{ t('bugs.save') }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showResolve" :title="t('bugs.batchResolve')" @close="showResolve = false">
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <Label class="sr-only" for="resolve-kind">{{ t('bugs.batchResolve') }}</Label>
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
        {{ t(`bugs.resolutionValue.${item}`) }}
      </option>
    </Select>
    <Label v-if="resolution === 'duplicate'" class="mt-3" for="bug-duplicate">
      {{ t('bugs.duplicate') }}
      <Input id="bug-duplicate" v-model="duplicateOf" />
    </Label>
    <template #footer>
      <Button variant="ghost" type="button" @click="showResolve = false">{{
        t('actions.cancel')
      }}</Button>
      <Button @click="runResolve">{{ t('bugs.save') }}</Button>
    </template>
  </Dialog>
</template>
