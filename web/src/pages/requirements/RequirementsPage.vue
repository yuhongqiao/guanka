<script setup lang="ts">
import { Download, Plus } from '@lucide/vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import BugIntake from '@/pages/bugs/BugIntake.vue'
import MoveRequirements from './MoveRequirements.vue'
import RequirementIntake from '@/components/RequirementIntake.vue'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import PhaseMark from '@/components/templates/PhaseMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Select from '@/components/ui/select.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { pagerState } from '@/lib/list-query'
import { useListAddress, useProjectLists, saveCSV, useQuickEntry } from '@/lib/work-list'
import { succeeded } from '@/lib/toast'
import { PHASES, projectWritable, canReportBug } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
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
  query,
  paging,
  pageSize,
  offset,
  selected,
  setQuery,
  clearFilters,
  setOffset,
  toggleSort,
  headerSort,
} = useListAddress(['q', 'version', 'phase', 'priority', 'ownerId'])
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
const canReport = computed(
  () => projectWritable(projectInfo.value?.status) && canReportBug(projectInfo.value?.myRole),
)
const reportFor = ref<{ code: string; version: string }>()
const reporting = ref(false)
function report(item: (typeof items.value)[number]) {
  reportFor.value = { code: item.code, version: item.version }
  reporting.value = true
}
const pager = computed(() => pagerState(offset.value, page.value?.total, pageSize))
const owners = computed(() => new Map(humans.value.map((m) => [m.userId, m.name])))
function phaseStatus(item: (typeof items.value)[number], phase: string) {
  return item.phases.find((row) => row.phase === phase)?.status ?? 'not_started'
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
    await queryClient.invalidateQueries({
      queryKey: ['projects', project.value],
      predicate: (q) =>
        ['requirements', 'board', 'activity', 'requirement'].includes(String(q.queryKey[2])),
    })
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
          query: filters.value,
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
    ]"
    view="all"
    @update:view="$event === 'pool' && router.push({ name: 'backlog', params: { project } })"
  >
    <template #actions>
      <Button variant="ghost" @click="download"
        ><span class="flex items-center gap-2"
          ><Download :size="15" aria-hidden="true" />{{ t('requirements.export') }}</span
        ></Button
      >
      <Button v-if="worker" @click="register()"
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
    <template v-if="worker && selected.length" #batch>
      <span class="text-sm">{{ t('nav.selected', { count: selected.length }) }}</span>
      <Button variant="ghost" @click="startNext">{{ t('scope.startNext') }}</Button>
      <MoveRequirements
        v-model="selected"
        :project="project"
        :versions="versions?.items ?? []"
        :items="items"
      />
    </template>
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
              : projectWritable(projectInfo?.status)
                ? t('requirements.empty')
                : t('requirements.emptyQuiet')
          }}
        </p>
        <Button v-if="worker" @click="register()">{{ t('board.register') }}</Button>
      </template>
      <div class="overflow-x-auto rounded-lg border bg-white">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="fit p-2"></th>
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
              <th class="fit p-2">{{ t('requirements.phase') }}</th>
              <th
                v-for="phase in PHASES"
                :key="phase"
                class="fit p-2"
                :title="t(`phase.${phase}`)"
                :aria-label="t(`phase.${phase}`)"
              >
                {{ t(`phaseShort.${phase}`) }}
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
              <SortHeader class="fit" :order="headerSort('updated')" @sort="toggleSort('updated')">
                {{ t('requirements.updated') }}
              </SortHeader>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in items" :key="item.code" class="border-b">
              <td class="fit p-2">
                <input
                  v-model="selected"
                  type="checkbox"
                  :aria-label="item.code"
                  :value="item.code"
                />
              </td>
              <td class="fit p-2">
                <RouterLink
                  class="cell-fit underline"
                  :to="`/projects/${project}/requirements/${item.code}`"
                >
                  {{ item.code }}
                </RouterLink>
              </td>
              <td class="primary p-2">
                <RouterLink
                  class="cell-clip quiet-link hover:text-primary"
                  :to="`/projects/${project}/requirements/${item.code}`"
                  :title="item.name"
                  >{{ item.name }}</RouterLink
                >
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
              <td class="fit p-2">{{ item.version || t('requirements.pool') }}</td>
              <td class="fit p-2">
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
              </td>
              <td v-for="phase in PHASES" :key="phase" class="fit p-2">
                <PhaseMark :status="phaseStatus(item, phase)" :label="t(`phase.${phase}`)" />
              </td>
              <td class="fit p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="fit p-2">{{ owners.get(item.ownerId) || t('states.none') }}</td>
              <td class="fit p-2">{{ item.taskCount }}</td>
              <td class="fit p-2">
                {{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <template v-if="pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="page?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
    <KeepAlive :key="project"
      ><RequirementIntake
        v-if="worker"
        :key="mode"
        v-model="showRegister"
        :mode="mode"
        :project="project"
        :manager="projectInfo?.myRole === 'manager'"
        :versions="versions?.items ?? []"
        :initial-version="filters.version ?? ''"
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
      />
    </KeepAlive>
  </ListPage>
</template>
