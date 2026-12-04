<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canWork, projectWritable } from '@/lib/phases'
import { showWhen } from '@/lib/date'
import { activeSort, ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'

type Step = { action: string; expected: string }

const pageSize = 20
const kinds = ['functional', 'api', 'performance', 'security', 'other'] as const
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const showCreate = ref(false)
const form = reactive({
  title: '',
  requirement: '',
  kind: 'functional',
  priority: '3',
  precondition: '',
})
const steps = ref<Step[]>([{ action: '', expected: '' }])

const view = computed(() => (route.query.view === 'coverage' ? 'coverage' : 'list'))
const offset = computed(() => listOffset(route.query.offset))
const listQuery = computed(() => ({
  search: queryText(route.query.q) || undefined,
  requirement: queryText(route.query.requirement) || undefined,
  kind: queryText(route.query.kind) || undefined,
  priority: queryText(route.query.priority) || undefined,
  status: queryText(route.query.status) || undefined,
  sort: queryText(route.query.sort) || undefined,
  order: queryText(route.query.order) || undefined,
  limit: String(pageSize),
  offset: String(offset.value),
}))

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: list,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'cases', 'list', listQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/cases', {
        params: { path: { project: project.value }, query: listQuery.value },
      }),
    ),
  enabled: computed(() => view.value === 'list'),
})
const {
  data: coverage,
  isPending: coveragePending,
  error: coverageError,
  refetch: refetchCoverage,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'cases',
    'coverage',
    queryText(route.query.version),
  ]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/case-coverage', {
        params: {
          path: { project: project.value },
          query: { version: queryText(route.query.version) || undefined },
        },
      }),
    ),
  enabled: computed(() => view.value === 'coverage'),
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
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})

const worker = computed(
  () => projectWritable(projectInfo.value?.status) && canWork(projectInfo.value?.myRole),
)
const rows = computed(() => list.value?.items ?? [])
const coverageRows = computed(() => coverage.value?.items ?? [])
const pager = computed(() => pagerState(offset.value, list.value?.total, pageSize))
const views = computed(() => [
  { id: 'list', label: t('cases.list') },
  { id: 'coverage', label: t('cases.coverage') },
])
const pending = computed(() =>
  view.value === 'coverage' ? coveragePending.value : isPending.value,
)
const failed = computed(() => (view.value === 'coverage' ? coverageError.value : loadError.value))

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

function setQuery(patch: Record<string, string | undefined>, resetOffset = true) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  delete next.page
  if (resetOffset) delete next.offset
  void router.replace({ query: next })
}

function setOffset(nextOffset: number) {
  setQuery({ offset: nextOffset > 0 ? String(nextOffset) : undefined }, false)
}

function currentSort() {
  return activeSort(queryText(route.query.sort), queryText(route.query.order), 'number', 'desc')
}

function toggleSort(key: string) {
  const current = currentSort()
  setQuery(nextSort(current.sort, current.order, key))
}

function headerSort(key: string) {
  const current = currentSort()
  return ariaSort(current.sort, current.order, key)
}

const filtered = computed(() =>
  ['q', 'requirement', 'kind', 'priority', 'status'].some(
    (key) => queryText(route.query[key]) !== '',
  ),
)

function resultLabel(value: string) {
  if (!value || value === 'pending') return t('cases.result.pending')
  if (value === 'pass' || value === 'fail' || value === 'blocked' || value === 'skipped') {
    return t(`cases.result.${value}`)
  }
  return value
}

function clearList() {
  setQuery({
    q: undefined,
    requirement: undefined,
    kind: undefined,
    priority: undefined,
    status: undefined,
  })
}

function openCreate() {
  error.value = null
  form.title = ''
  form.requirement = ''
  form.kind = 'functional'
  form.priority = '3'
  form.precondition = ''
  steps.value = [{ action: '', expected: '' }]
  showCreate.value = true
}

async function createCase() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/cases', {
        params: { path: { project: project.value } },
        body: {
          title: form.title,
          requirement: form.requirement,
          kind: form.kind,
          priority: Number(form.priority),
          precondition: form.precondition,
          steps: steps.value,
        },
      }),
    )
    showCreate.value = false
    succeeded(translate('cases.created'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function retry() {
  if (view.value === 'coverage') void refetchCoverage()
  else void refetch()
}
</script>

<template>
  <ListPage
    :title="t('cases.title')"
    :total="view === 'list' ? list?.total : coverage?.total"
    :views="views"
    :view="view"
    @update:view="setQuery({ view: $event === 'list' ? undefined : $event })"
  >
    <template #actions>
      <Button v-if="worker && view === 'list'" @click="openCreate">{{ t('cases.create') }}</Button>
    </template>
    <template #filters>
      <FilterBar v-if="view === 'list'" @clear="clearList">
        <SearchField
          :model-value="queryText(route.query.q)"
          :label="t('cases.search')"
          testid="case-search"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="queryText(route.query.requirement)"
          data-testid="filter-requirement"
          @update:model-value="setQuery({ requirement: $event || undefined })"
        >
          <option value="">{{ t('cases.allRequirement') }}</option>
          <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.kind)"
          data-testid="filter-kind"
          @update:model-value="setQuery({ kind: $event || undefined })"
        >
          <option value="">{{ t('cases.allKind') }}</option>
          <option v-for="kind in kinds" :key="kind" :value="kind">
            {{ t(`cases.kindValue.${kind}`) }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.priority)"
          data-testid="filter-priority"
          @update:model-value="setQuery({ priority: $event || undefined })"
        >
          <option value="">{{ t('cases.allPriority') }}</option>
          <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            {{ level }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.status)"
          data-testid="filter-status"
          @update:model-value="setQuery({ status: $event || undefined })"
        >
          <option value="">{{ t('cases.allStatus') }}</option>
          <option value="active">{{ t('cases.statusValue.active') }}</option>
          <option value="obsolete">{{ t('cases.statusValue.obsolete') }}</option>
        </Select>
      </FilterBar>
      <FilterBar v-else>
        <Select
          :model-value="queryText(route.query.version)"
          data-testid="filter-version"
          @update:model-value="setQuery({ version: $event || undefined })"
        >
          <option value="">{{ t('cases.allVersion') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
      </FilterBar>
    </template>
    <Alert v-if="error && !showCreate">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="pending" :error="failed" @retry="retry()">
      <template v-if="view === 'list'">
        <EmptyState v-if="rows.length === 0">
          <p>
            {{
              filtered
                ? t('cases.noMatch')
                : projectWritable(projectInfo?.status)
                  ? t('cases.empty')
                  : t('cases.emptyQuiet')
            }}
          </p>
          <Button v-if="worker && !filtered" @click="openCreate">{{ t('cases.create') }}</Button>
        </EmptyState>
        <div v-else class="overflow-x-auto" data-testid="case-list">
          <table class="list-table w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <SortHeader class="fit" :order="headerSort('number')" @sort="toggleSort('number')">
                  {{ t('cases.code') }}
                </SortHeader>
                <th data-primary class="primary p-2">{{ t('cases.name') }}</th>
                <th class="fit p-2">{{ t('cases.requirement') }}</th>
                <th class="fit p-2">{{ t('cases.kind') }}</th>
                <th class="fit p-2">{{ t('cases.priority') }}</th>
                <th class="fit p-2">{{ t('cases.latest') }}</th>
                <SortHeader
                  class="fit"
                  :order="headerSort('updated')"
                  @sort="toggleSort('updated')"
                >
                  {{ t('cases.updated') }}
                </SortHeader>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in rows" :key="item.id" class="border-b">
                <td class="fit p-2">
                  <RouterLink
                    class="cell-fit text-primary"
                    :to="`/projects/${project}/cases/${item.code}`"
                    >{{ item.code }}</RouterLink
                  >
                </td>
                <td class="primary p-2">
                  <span class="cell-clip" :title="item.title">{{ item.title }}</span>
                </td>
                <td class="fit p-2">{{ item.requirement }}</td>
                <td class="fit p-2">{{ t(`cases.kindValue.${item.kind}`) }}</td>
                <td class="fit p-2">{{ item.priority }}</td>
                <td class="fit p-2">
                  <span class="pill" :data-tone="item.latestResult || 'pending'">{{
                    resultLabel(item.latestResult)
                  }}</span>
                </td>
                <td class="fit p-2">
                  {{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-else>
        <EmptyState v-if="coverageRows.length === 0">
          <p>{{ t('cases.coverageEmpty') }}</p>
        </EmptyState>
        <div v-else class="overflow-x-auto" data-testid="coverage-list">
          <table class="list-table w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="fit p-2">{{ t('cases.requirement') }}</th>
                <th data-primary class="primary p-2">{{ t('cases.name') }}</th>
                <th class="fit p-2">{{ t('cases.title') }}</th>
                <th class="fit p-2">{{ t('cases.passed') }}</th>
                <th class="fit p-2">{{ t('cases.failed') }}</th>
                <th class="fit p-2">{{ t('cases.blocked') }}</th>
                <th class="fit p-2">{{ t('cases.skipped') }}</th>
                <th class="fit p-2">{{ t('cases.notRun') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in coverageRows" :key="item.requirement" class="border-b">
                <td class="fit p-2">{{ item.requirement }}</td>
                <td class="primary p-2">
                  <span class="cell-clip" :title="item.name">{{ item.name }}</span>
                </td>
                <td class="fit p-2">
                  <span v-if="item.caseCount === 0" class="pill">{{ t('cases.noCases') }}</span>
                  <span v-else>{{ item.caseCount }}</span>
                </td>
                <td class="fit p-2">{{ item.passed }}</td>
                <td class="fit p-2">{{ item.failed }}</td>
                <td class="fit p-2">{{ item.blocked }}</td>
                <td class="fit p-2">{{ item.skipped }}</td>
                <td class="fit p-2">{{ item.notRun }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </AsyncState>
    <template v-if="view === 'list' && pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="list?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
  </ListPage>

  <Sheet :open="showCreate" :title="t('cases.create')" @close="showCreate = false">
    <form id="create-case" class="grid gap-4" @submit.prevent="createCase">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="case-title">{{ t('cases.name') }}</Label>
      <Input id="case-title" v-model="form.title" required data-testid="case-title" />
      <Label for="case-requirement">{{ t('cases.requirement') }}</Label>
      <Select
        id="case-requirement"
        v-model="form.requirement"
        required
        data-testid="case-requirement"
      >
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }} {{ item.name }}
        </option>
      </Select>
      <Label for="case-kind">{{ t('cases.kind') }}</Label>
      <Select id="case-kind" v-model="form.kind">
        <option v-for="kind in kinds" :key="kind" :value="kind">
          {{ t(`cases.kindValue.${kind}`) }}
        </option>
      </Select>
      <Label for="case-priority">{{ t('cases.priority') }}</Label>
      <Select id="case-priority" v-model="form.priority">
        <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
          {{ level }}
        </option>
      </Select>
      <Label for="case-precondition">{{ t('cases.precondition') }}</Label>
      <Textarea id="case-precondition" v-model="form.precondition" />
      <p class="text-sm font-medium">{{ t('cases.steps') }}</p>
      <div v-for="(step, index) in steps" :key="index" class="grid gap-2">
        <Label :for="`step-action-${index}`">{{ t('cases.action') }} {{ index + 1 }}</Label>
        <Input
          :id="`step-action-${index}`"
          v-model="step.action"
          :data-testid="`step-action-${index}`"
        />
        <Label :for="`step-expected-${index}`">{{ t('cases.expected') }} {{ index + 1 }}</Label>
        <Input
          :id="`step-expected-${index}`"
          v-model="step.expected"
          :data-testid="`step-expected-${index}`"
        />
        <Button
          v-if="steps.length > 1"
          type="button"
          variant="ghost"
          @click="steps.splice(index, 1)"
          >{{ t('cases.removeStep') }}</Button
        >
      </div>
      <Button type="button" variant="ghost" @click="steps.push({ action: '', expected: '' })">{{
        t('cases.addStep')
      }}</Button>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="create-case" data-testid="case-save">{{
        t('cases.create')
      }}</Button>
    </template>
  </Sheet>
</template>
