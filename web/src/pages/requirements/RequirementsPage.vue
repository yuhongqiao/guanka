<script setup lang="ts">
import RequirementHandoff from './RequirementHandoff.vue'
import RequirementPreview from './RequirementPreview.vue'
import QuickPhase from '@/pages/requirements/QuickPhase.vue'
import RequirementMetaLine from '@/components/RequirementMetaLine.vue'
import { ChevronDown, Download, Plus } from '@lucide/vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import BugIntake from '@/pages/bugs/BugIntake.vue'
import RequirementLifecycle from './RequirementLifecycle.vue'
import RequirementPhaseActions from './RequirementPhaseActions.vue'
import MoveRequirements from './MoveRequirements.vue'
import RequirementQuickEdit from './RequirementQuickEdit.vue'
import RequirementIntake from '@/components/RequirementIntake.vue'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import { useBugModules } from '@/pages/bugs/bug-modules'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import PhaseMark from '@/components/templates/PhaseMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Select from '@/components/ui/select.vue'
import { showDateTime, showWhen } from '@/lib/date'
import { canManageProject, plainError } from '@/lib/errors'
import { useListAddress, useProjectLists, saveCSV, useQuickEntry } from '@/lib/work-list'
import { succeeded } from '@/lib/toast'
import { PHASES, canPlanRequirements, projectWritable, canReportBug } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const { data: modules } = useBugModules(() => project.value)
const error = ref<unknown>(null)
const more = ref(false)
const showRegister = ref(false)
const mode = ref('requirement')
function register(kind = 'requirement') {
  mode.value = kind
  showRegister.value = true
}
useQuickEntry(['requirement', 'improvement', 'change'], register)
const { projectInfo, worker, versions, people } = useProjectLists(project)
const humans = computed(() => people.value.filter((m) => m.kind === 'human'))
const startNote = ref('')
const {
  filters,
  filtered,
  query: listQuery,
  paging,
  pageSize,
  offset,
  selected,
  setQuery,
  clearFilters,
  setOffset,
  toggleSort,
  headerSort,
} = useListAddress(
  [
    'q',
    'version',
    'phase',
    'status',
    'priority',
    'ownerId',
    'moduleId',
    'participantId',
    'handoff',
  ],
  'created',
  'desc',
)
const state = computed(() =>
  route.query.state === 'closed' || route.query.state === 'trash' ? route.query.state : undefined,
)
const query = computed(() => ({ ...listQuery.value, state: state.value }))
const editable = computed(
  () =>
    !state.value &&
    projectWritable(projectInfo.value?.status) &&
    canPlanRequirements(projectInfo.value?.myRole),
)
const me = queryClient.getQueryData<{ id: string }>(['me'])?.id
const preview = ref('')
const adjusting = ref('')
const hasActions = computed(
  () => editable.value || items.value.some((item) => item.allowedActions?.length),
)
function changeView(view: string) {
  if (view === 'pool') return router.push({ name: 'backlog', params: { project: project.value } })
  setQuery({ state: view === 'all' ? undefined : view })
}
function sortCreated() {
  setQuery({ sort: 'created', order: headerSort('created') === 'descending' ? 'asc' : 'desc' })
}
const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'requirements',
    'list',
    query.value,
    paging.value,
  ]),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: {
          path: { project: project.value },
          query: { ...query.value, ...paging.value, overview: true },
        },
        signal,
      }),
    ),
})
const items = computed(() => page.value?.items ?? [])
type Requirement = (typeof items.value)[number]
const mover = ref<InstanceType<typeof MoveRequirements>>()
const editing = ref('')
const starting = ref('')
watch(items, (rows) => {
  if (!selected.value.length) return
  const visible = new Set(rows.map((row) => row.code))
  selected.value = selected.value.filter((code) => visible.has(code))
})
watch(
  () => route.fullPath,
  () => {
    preview.value = ''
    editing.value = ''
    adjusting.value = ''
    startNote.value = ''
    error.value = null
  },
)
const canReport = computed(
  () =>
    !state.value &&
    projectWritable(projectInfo.value?.status) &&
    canReportBug(projectInfo.value?.myRole),
)
const reportFor = ref<Requirement>()
const reporting = ref(false)
function report(item: Requirement) {
  reportFor.value = item
  reporting.value = true
}
const owners = computed(() => new Map(humans.value.map((m) => [m.userId, m.name])))
function phaseStatus(item: Requirement, phase: string) {
  return item.phases.find((row) => row.phase === phase)?.status ?? 'not_started'
}

function current(item: Requirement) {
  return item.phases.find((row) => row.phase === item.currentPhase)
}
function startable(item: Requirement) {
  return item.phases.find(
    (row) => row.phase === item.currentPhase && row.allowedActions.includes('start'),
  )
}

function edited(item: Requirement) {
  if (editing.value === item.id) editing.value = ''
  return refreshRequirements()
}

async function phaseChanged() {
  adjusting.value = ''
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}
function refreshRequirements() {
  return queryClient.invalidateQueries({
    queryKey: ['projects', project.value],
    predicate: (q) =>
      ['requirements', 'backlog', 'board', 'activity', 'requirement'].includes(
        String(q.queryKey[2]),
      ),
  })
}

async function startPhase(item: Requirement) {
  const phase = startable(item)
  if (!phase || starting.value) return
  starting.value = item.code
  error.value = null
  startNote.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/start', {
        params: { path: { project: project.value, req: item.code, phase: phase.phase } },
        body: { rowVersion: phase.rowVersion },
      }),
    )
    succeeded(t('requirement.started'))
    await refreshRequirements()
  } catch (err) {
    error.value = err
  } finally {
    starting.value = ''
  }
}

function startFailureLine(item: { code: string; error: string; status?: string }) {
  const statusKey = item.status ? `status.${item.status}` : ''
  const statusText = statusKey ? translate(statusKey) : ''
  const shown = statusText === statusKey ? (item.status ?? '') : statusText
  const key = `errors.${item.error}`
  const sentence = translate(key, { status: shown })
  const reason = sentence === key ? translate('errors.UNKNOWN', { code: item.error }) : sentence
  return translate('scope.startFailed', { code: item.code, reason })
}

async function startNext() {
  error.value = null
  startNote.value = ''
  try {
    const result = await call(
      api.POST('/api/projects/{project}/requirements/start-next', {
        params: { path: { project: project.value } },
        body: { codes: selected.value },
      }),
    )
    const failed = result.failed ?? []
    succeeded(translate('scope.started', { count: result.started.length }))
    if (failed.length > 0) {
      startNote.value = failed.map((item) => startFailureLine(item)).join('；')
    } else {
      selected.value = []
    }
    await refreshRequirements()
  } catch (err) {
    error.value = err
  }
}

async function download() {
  error.value = null
  try {
    const file = await call(
      api.GET('/api/projects/{project}/requirements-export', {
        params: {
          path: { project: project.value },
          query: query.value,
        },
      }),
    )
    saveCSV(file)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage
    :title="t('requirements.title')"
    :total="page?.total"
    :views="[
      { id: 'all', label: t('requirements.allItems') },
      { id: 'pool', label: t('backlog.title') },
      { id: 'closed', label: t('requirements.closed') },
      ...(canManageProject(projectInfo) || projectInfo?.myRole === 'manager'
        ? [{ id: 'trash', label: t('requirements.trash') }]
        : []),
    ]"
    :view="state ?? 'all'"
    @update:view="changeView"
  >
    <template #actions>
      <Button variant="ghost" @click="download"
        ><span class="flex items-center gap-2"
          ><Download :size="15" aria-hidden="true" />{{ t('requirements.export') }}</span
        ></Button
      >
      <Button v-if="editable" @click="register()"
        ><span class="flex items-center gap-1"
          ><Plus :size="17" aria-hidden="true" />{{ t('board.register') }}</span
        ></Button
      >
    </template>
    <template #filters>
      <FilterBar v-model:expanded="more" :clearable="filtered" @clear="clearFilters">
        <SearchField
          :model-value="filters.q"
          :label="t('requirements.search')"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="filters.version ?? ''"
          :aria-label="t('requirements.version')"
          name="version"
          @update:model-value="setQuery({ version: $event || undefined })"
        >
          <option value="">{{ t('requirements.allVersion') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Select
          :model-value="filters.phase"
          :aria-label="t('requirements.phase')"
          name="phase"
          @update:model-value="setQuery({ phase: $event || undefined })"
        >
          <option value="">{{ t('requirements.allPhase') }}</option>
          <option v-for="phase in PHASES" :key="phase" :value="phase">
            {{ t(`phase.${phase}`) }}
          </option>
        </Select>
        <Select
          :model-value="filters.status ?? ''"
          name="status"
          :aria-label="t('requirements.phaseStatus')"
          @update:model-value="setQuery({ status: $event || undefined })"
        >
          <option value="">{{ t('requirements.allStatuses') }}</option>
          <option
            v-for="status in ['not_started', 'in_progress', 'pending_review', 'blocked']"
            :key="status"
            :value="status"
          >
            {{ t(`status.${status}`) }}
          </option>
          <option value="done">{{ t('requirements.finished') }}</option>
        </Select>
        <Select
          :model-value="filters.moduleId ?? ''"
          name="moduleId"
          :aria-label="t('bugs.module')"
          class="max-w-40"
          @update:model-value="setQuery({ moduleId: $event || undefined })"
        >
          <option value="">{{ t('bugs.allModules') }}</option>
          <option value="none">{{ t('bugs.unclassified') }}</option>
          <option v-for="item in modules?.items" :key="item.id" :value="item.id">
            {{ item.name }}
          </option>
        </Select>
        <Select
          name="handoff"
          :aria-label="t('requirements.allHandoffs')"
          :model-value="filters.handoff ?? ''"
          @update:model-value="setQuery({ handoff: $event || undefined })"
        >
          <option value="">{{ t('requirements.allHandoffs') }}</option>
          <option
            v-for="s in ['pending', 'testing', 'returned', 'retest', 'verified', 'accepted']"
            :key="s"
            :value="s"
          >
            {{ t(`requirements.handoffStatus.${s}`) }}
          </option>
        </Select>
        <label v-if="me" class="flex items-center gap-2 text-sm whitespace-nowrap"
          ><input
            type="checkbox"
            :checked="filters.participantId === me"
            @change="setQuery({ participantId: filters.participantId === me ? undefined : me })"
          />{{ t('requirements.mine') }}</label
        >
        <template #more>
          <Select
            :model-value="filters.priority"
            name="priority"
            :aria-label="t('priority.label')"
            @update:model-value="setQuery({ priority: $event || undefined })"
          >
            <option value="">{{ t('requirements.allPriority') }}</option>
            <option value="low">{{ t('priority.low') }}</option>
            <option value="medium">{{ t('priority.medium') }}</option>
            <option value="high">{{ t('priority.high') }}</option>
          </Select>
          <Select
            :model-value="filters.ownerId"
            name="owner"
            :aria-label="t('requirement.owner')"
            @update:model-value="setQuery({ ownerId: $event || undefined })"
          >
            <option value="">{{ t('requirements.allOwner') }}</option>
            <option v-for="member in humans" :key="member.id" :value="member.userId">
              {{ member.name }}
            </option>
          </Select>
        </template>
      </FilterBar>
    </template>
    <template v-if="!more && (filters.priority || filters.ownerId)" #chips>
      <button
        v-if="filters.priority"
        type="button"
        class="chip"
        @click="setQuery({ priority: undefined })"
      >
        {{ t(`priority.${filters.priority}`) }} ✕
      </button>
      <button
        v-if="filters.ownerId"
        type="button"
        class="chip"
        @click="setQuery({ ownerId: undefined })"
      >
        {{ owners.get(filters.ownerId) || t('requirement.owner') }} ✕
      </button>
    </template>
    <template v-if="editable && selected.length" #batch>
      <span class="text-sm">{{ t('nav.selected', { count: selected.length }) }}</span>
      <RequirementHandoff
        batch
        :project="project"
        :items="items.filter((r) => selected.includes(r.code))"
        :people="humans"
        @saved="selected = []"
      />
      <Button v-if="worker" variant="ghost" @click="startNext">{{ t('scope.startNext') }}</Button>
      <Button variant="ghost" @click="mover?.start()">{{ t('requirements.move') }}</Button>
    </template>
    <MoveRequirements
      v-if="editable"
      :key="project"
      ref="mover"
      v-model="selected"
      :project="project"
      :versions="versions?.items ?? []"
      :items="items"
    />
    <Alert v-if="error && !showRegister">{{ plainError(translate, error) }}</Alert>
    <Alert v-if="startNote" data-testid="start-next-failed">{{ startNote }}</Alert>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="items.length === 0"
      @retry="refetch()"
    >
      <template #empty>
        <p>
          {{
            filtered
              ? t('requirements.noMatch')
              : state
                ? t(`requirements.${state}Empty`)
                : projectWritable(projectInfo?.status)
                  ? t('requirements.empty')
                  : t('requirements.emptyQuiet')
          }}
        </p>
        <Button v-if="editable" @click="register()">{{ t('board.register') }}</Button>
      </template>
      <div class="requirement-list overflow-x-auto rounded-lg border bg-white">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th v-if="editable" class="fit p-2"></th>
              <SortHeader class="fit" :order="headerSort('code')" @sort="toggleSort('code')">
                {{ t('board.requirement') }}
              </SortHeader>
              <SortHeader
                data-primary
                class="primary"
                :order="headerSort('name')"
                @sort="toggleSort('name')"
              >
                {{ t('board.name') }}
              </SortHeader>
              <th class="fit p-2">
                <span class="block">{{ t('requirements.bugs') }}</span><span
                  class="block text-xs font-normal"
                  >{{ t('requirements.bugRatio') }}</span
                >
              </th>
              <th class="fit p-2">{{ t('requirements.version') }}</th>
              <th class="fit p-2">
                <div class="phase-progress">
                  {{ t('requirements.phase') }}
                  <div class="steps">
                    <span v-for="phase in PHASES" :key="phase" :title="t(`phase.${phase}`)">
                      {{ t(`phaseShort.${phase}`) }}
                    </span>
                  </div>
                </div>
              </th>
              <SortHeader
                class="fit"
                :order="headerSort('priority')"
                @sort="toggleSort('priority')"
              >
                {{ t('priority.label') }}
              </SortHeader>
              <th class="fit p-2">{{ t('requirement.owner') }}</th>
              <th class="fit p-2">{{ t('requirements.tasks') }}</th>
              <SortHeader class="fit" :order="headerSort('created')" @sort="sortCreated">
                {{ t('requirements.created') }}
              </SortHeader>
              <SortHeader class="fit" :order="headerSort('updated')" @sort="toggleSort('updated')">
                {{ t('requirements.updated') }}
              </SortHeader>
              <th v-if="hasActions" class="fit p-2">{{ t('requirements.actions') }}</th>
            </tr>
          </thead>
          <tbody v-for="item in items" :key="item.id" class="border-b last:border-b-0">
            <tr :class="{ 'bg-primary-soft': editing === item.id }">
              <td v-if="editable" class="fit p-2">
                <input
                  v-model="selected"
                  type="checkbox"
                  :aria-label="item.code"
                  :value="item.code"
                />
              </td>
              <td class="fit p-2">
                <span v-if="item.deletedAt">{{ item.code }}</span>
                <RouterLink
                  v-else
                  class="cell-fit underline"
                  :to="`/projects/${project}/requirements/${item.code}`"
                >
                  {{ item.code }}
                </RouterLink>
              </td>
              <td class="primary p-2">
                <div v-if="item.deletedAt" class="[overflow-wrap:anywhere]">
                  {{ item.name }}
                  <span class="block text-xs text-muted">{{
                    t('requirements.restoreWhere', {
                      state: t(item.closedAt ? 'requirements.closed' : 'requirements.allItems'),
                    })
                  }}</span>
                </div>
                <RouterLink
                  v-else
                  class="quiet-link block [overflow-wrap:anywhere] hover:text-primary"
                  :to="`/projects/${project}/requirements/${item.code}`"
                  :title="item.name"
                  >{{ item.name }}</RouterLink
                >
                <div class="flex flex-wrap items-baseline gap-x-3">
                  <RequirementMetaLine :item="item" />
                  <button
                    v-if="!item.deletedAt"
                    type="button"
                    class="inline-flex items-center gap-1 text-xs whitespace-nowrap text-primary hover:underline"
                    :aria-expanded="preview === item.id"
                    @click="preview = preview === item.id ? '' : item.id"
                  >
                    <ChevronDown
                      :size="14"
                      aria-hidden="true"
                      :class="preview === item.id ? 'rotate-180' : ''"
                    />
                    {{ t(preview === item.id ? 'requirements.collapse' : 'requirements.preview') }}
                  </button>
                </div>
                <RequirementHandoff
                  v-if="!item.deletedAt"
                  :expanded="preview === item.id"
                  :project="project"
                  :items="[item]"
                  :people="humans"
                />
                <RouterLink
                  v-if="
                    !item.deletedAt &&
                    (item.changeSource || item.relation === 'change' || item.appended)
                  "
                  class="pill mt-1 hover:underline"
                  data-tone="blocked"
                  :to="{
                    name: 'requirement',
                    params: { project, req: item.changeSource || item.code },
                  }"
                >
                  {{ t('requirements.changed')
                  }}<template v-if="item.changeSource && item.changeSource !== item.code">
                    · {{ item.changeSource }}</template
                  >
                </RouterLink>
              </td>
              <td class="fit p-2">
                <div class="flex items-center gap-1">
                  <RouterLink
                    class="inline-flex min-w-9 items-center justify-center gap-1 text-sm tabular-nums hover:underline"
                    :to="{ name: 'bugs', params: { project }, query: { requirement: item.code } }"
                    :title="t('requirements.counts', { code: item.code, ...item.bugs })"
                    :aria-label="t('requirements.counts', { code: item.code, ...item.bugs })"
                    data-testid="linked-bugs"
                    ><span
                      :class="item.bugs?.unclosed ? 'font-semibold text-danger' : 'text-muted'"
                      >{{ item.bugs?.unclosed ?? 0 }}</span
                    ><span class="text-muted">/ {{ item.bugs?.total ?? 0 }}</span></RouterLink
                  >
                  <button
                    v-if="canReport"
                    class="grid size-6 place-items-center rounded text-primary hover:bg-primary-soft"
                    type="button"
                    :title="t('requirements.report', { code: item.code })"
                    :aria-label="t('requirements.report', { code: item.code })"
                    data-testid="report-bug"
                    @click="report(item)"
                  >
                    <Plus :size="16" />
                  </button>
                </div>
              </td>
              <td class="fit p-2">
                <span class="block max-w-24 truncate" :title="item.version">{{
                  item.version || t('requirements.pool')
                }}</span>
              </td>
              <td class="fit p-2">
                <div class="phase-progress">
                  <div class="flex items-center gap-2">
                    <div>
                      <span>{{
                        item.currentPhase
                          ? t(`phase.${item.currentPhase}`)
                          : t('requirements.finished')
                      }}</span>
                      <span v-if="current(item)" class="block text-xs text-muted">{{
                        t(`status.${current(item)?.status}`)
                      }}</span>
                    </div>
                    <div class="flex flex-col items-start gap-0.5">
                      <QuickPhase
                        v-if="editable && item.quickTarget"
                        :people="humans"
                        :project="project"
                        :item="item"
                        :versions="versions?.items"
                        :manager="projectInfo?.myRole === 'manager'"
                      />
                      <button
                        v-if="
                          editable &&
                          item.version &&
                          current(item) &&
                          (current(item)?.allowedActions.length || current(item)?.reviewId)
                        "
                        type="button"
                        class="text-xs text-primary hover:underline"
                        :aria-label="t('requirements.adjustTitle', { code: item.code })"
                        :aria-expanded="adjusting === item.id"
                        @click="adjusting = adjusting === item.id ? '' : item.id"
                      >
                        {{ t('requirements.adjust') }}
                      </button>
                      <button
                        v-if="editable && startable(item)"
                        type="button"
                        class="block text-xs text-primary hover:underline disabled:opacity-50"
                        data-testid="start-phase"
                        :aria-label="
                          t('requirements.startPhase', {
                            code: item.code,
                            phase: t(`phase.${item.currentPhase}`),
                          })
                        "
                        :disabled="!!starting"
                        @click="startPhase(item)"
                      >
                        {{ t('actions.start') }}
                      </button>
                    </div>
                  </div>
                  <div class="steps">
                    <PhaseMark
                      v-for="phase in PHASES"
                      :key="phase"
                      :status="phaseStatus(item, phase)"
                      :label="t(`phase.${phase}`)"
                    />
                  </div>
                </div>
              </td>
              <td class="fit p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="fit p-2">
                <span class="block max-w-24 truncate" :title="owners.get(item.ownerId)">{{
                  owners.get(item.ownerId) ||
                  (item.productId || item.developerId || item.testerId
                    ? t('states.none')
                    : t('requirement.unassigned'))
                }}</span>
              </td>
              <td class="fit p-2">{{ item.taskCount }}</td>
              <td class="fit p-2 text-[13px] tabular-nums">
                <time :datetime="item.createdAt" :title="showDateTime(item.createdAt)">
                  {{ showDateTime(item.createdAt).slice(0, 10) }}
                  <span class="block text-xs text-muted">{{
                    showDateTime(item.createdAt).slice(11)
                  }}</span>
                </time>
              </td>
              <td
                class="fit p-2 text-[13px] tabular-nums text-muted"
                :title="showDateTime(item.updatedAt)"
              >
                {{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}
              </td>
              <td v-if="hasActions" class="fit p-2">
                <div
                  class="grid w-max items-center gap-x-3 text-[13px] text-primary"
                  :class="{ 'grid-cols-[max-content_max-content]': !item.deletedAt }"
                >
                  <template v-if="editable">
                    <button
                      type="button"
                      class="py-1 hover:underline"
                      data-testid="quick-edit"
                      :aria-label="t('requirements.quickEdit', { code: item.code })"
                      :aria-expanded="editing === item.id"
                      @click="editing = editing === item.id ? '' : item.id"
                    >
                      {{ t('requirements.edit') }}
                    </button>
                    <button
                      type="button"
                      class="py-1 hover:underline disabled:opacity-50"
                      data-testid="move-requirement"
                      :aria-label="t('requirements.moveRow', { code: item.code })"
                      :disabled="!versions"
                      @click="mover?.start(item)"
                    >
                      {{ t('requirements.moveShort') }}
                    </button>
                  </template>
                  <RequirementLifecycle
                    v-if="item.allowedActions?.length"
                    :key="item.rowVersion"
                    :project="project"
                    :item="item"
                    :versions="versions?.items"
                  />
                </div>
              </td>
            </tr>
            <tr v-if="!item.deletedAt && preview === item.id" class="bg-canvas">
              <td colspan="12">
                <RequirementPreview :id="item.id" :project="project" :code="item.code" />
              </td>
            </tr>
            <tr v-if="editable && adjusting === item.id" class="bg-canvas">
              <td colspan="12">
                <RequirementPhaseActions
                  :key="item.currentPhase + ':' + current(item)?.rowVersion"
                  :item="item"
                  :project="project"
                  :can-manage="canManageProject(projectInfo)"
                  @close="adjusting = ''"
                  @saved="phaseChanged"
                />
              </td>
            </tr>
            <tr v-if="editable && editing === item.id" class="bg-canvas">
              <td colspan="12">
                <RequirementQuickEdit
                  :project="project"
                  :item="item"
                  :humans="humans"
                  @close="editing = ''"
                  @saved="edited(item)"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <ListPager
      :offset="offset"
      :total="page?.total"
      :page-size="pageSize"
      @update:offset="setOffset"
    />
    <KeepAlive :key="project"
      ><RequirementIntake
        v-if="editable"
        :key="mode"
        v-model="showRegister"
        :mode="mode"
        :project="project"
        :manager="projectInfo?.myRole === 'manager'"
        :versions="versions?.items"
        :initial-version="filters.version ?? ''"
        :initial-module="modules?.items.find((m) => m.id === filters.moduleId)?.id"
    /></KeepAlive>
    <KeepAlive>
      <BugIntake
        v-if="canReport && reportFor"
        :key="reportFor.code"
        v-model="reporting"
        :project="project"
        :people="people"
        :versions="versions?.items ?? []"
        :initial-version="reportFor.version"
        :initial-requirement="reportFor.code"
        :initial-developer="reportFor.developerId"
        :initial-module="reportFor.moduleId"
      />
    </KeepAlive>
  </ListPage>
</template>

<style scoped>
.requirement-list {
  container: requirements / inline-size;
}
.requirement-list :deep(table.list-table :is(th, td)) {
  padding-inline: 8px;
}
.phase-progress {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.steps {
  display: grid;
  grid-template-columns: repeat(6, 2.4rem);
  justify-items: center;
}
@container requirements (max-width: 1190px) {
  .requirement-list :deep(table.list-table :is(th, td)) {
    padding-inline: 5px;
  }
  .phase-progress {
    flex-direction: column;
    align-items: start;
    gap: 4px;
  }
  .steps {
    grid-template-columns: repeat(6, 1.375rem);
  }
  th .steps,
  .requirement-list :deep(th[aria-sort='none'] .sort-mark) {
    display: none;
  }
}
</style>
