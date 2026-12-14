<script setup lang="ts">
import { Download, Images, Plus, Rows3, WrapText } from '@lucide/vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import BugLedgerRow from './BugLedgerRow.vue'
import BugIntake from './BugIntake.vue'
import RequirementPicker from './RequirementPicker.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Select from '@/components/ui/select.vue'
import BugAction from './BugAction.vue'
import { useListAddress, useProjectLists, useQuickEntry, saveCSV } from '@/lib/work-list'
import { pagerState } from '@/lib/list-query'
import { plainError } from '@/lib/errors'
import { canReportBug, projectWritable } from '@/lib/phases'

type Bug = components['schemas']['Bug']
const route = useRoute()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const error = ref<unknown>()
const drafts = ref<Record<string, string>>({})
const showCreate = ref(false)
const createdId = ref('')
const more = ref(false)
const fullText = ref(false)
const action = ref('')
const single = ref<Bug>()
const {
  filters,
  query,
  paging,
  offset,
  pageSize,
  selected,
  setQuery,
  filtered,
  clearFilters,
  setOffset,
  headerSort,
  toggleSort,
} = useListAddress(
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
    'open',
    'hasImage',
  ],
  'number',
  'desc',
)
const { projectInfo, people, versions } = useProjectLists(
  project,
  computed(
    () =>
      more.value ||
      showCreate.value ||
      action.value === 'assign' ||
      !!(filters.value.assignee && filters.value.assignee !== 'me'),
  ),
  computed(() => more.value || showCreate.value),
)
const extraKeys = ['assignee', 'kind', 'version', 'requirement'] as const
const extraFilters = computed(() =>
  extraKeys.filter(
    (key) => filters.value[key] && !(key === 'assignee' && filters.value.assignee === 'me'),
  ),
)
function filterValue(key: (typeof extraKeys)[number]) {
  const value = filters.value[key]
  let label = value
  if (key === 'assignee')
    label = people.value.find((member) => (member.agentId || member.userId) === value)?.name
  if (key === 'kind') label = t(`bugs.kindValue.${value}`)
  return label ? `: ${label}` : ''
}
const canCreate = computed(
  () => projectWritable(projectInfo.value?.status) && canReportBug(projectInfo.value?.myRole),
)
useQuickEntry(['bug'], () => {
  showCreate.value = true
})
const listQuery = computed(() => {
  const { q, open, hasImage } = filters.value
  const rest: Record<string, string> = { ...query.value }
  delete rest.q
  delete rest.open
  return {
    ...rest,
    search: q,
    hasImage: hasImage === '1' ? true : undefined,
    open: open === '1' ? 'true' : undefined,
  }
})
const {
  data: list,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'bugs',
    'ledger',
    listQuery.value,
    paging.value,
  ]),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/bugs', {
        params: {
          path: { project: project.value },
          query: { ...listQuery.value, ...paging.value, ledger: true },
        },
        signal,
      }),
    ),
})
const rows = computed(() => list.value?.items ?? [])
watch(list, (page) => {
  if (page && offset.value && !page.items.length && offset.value >= page.total)
    setOffset(Math.max(0, Math.ceil(page.total / pageSize) - 1) * pageSize)
})
const picked = computed(() => rows.value.filter((b) => selected.value.includes(b.code)))
const pager = computed(() => pagerState(offset.value, list.value?.total, pageSize))
const bugViews = computed(() =>
  ['all', 'mine', 'reported', 'open', 'verify', 'closed'].map((id) => ({
    id,
    label: t(`bugs.${id}`),
  })),
)
const viewId = computed(() => {
  const { assignee, reporter, status, open } = filters.value
  if (assignee === 'me') return 'mine'
  if (reporter === 'me') return 'reported'
  if (status === 'closed') return 'closed'
  if (status === 'resolved') return 'verify'
  if (open === '1') return 'open'
  return status ? '' : 'all'
})
function shortcut(name: string) {
  if (name === 'all') return clearFilters()
  setQuery({
    assignee: name === 'mine' ? 'me' : undefined,
    reporter: name === 'reported' ? 'me' : undefined,
    open: name === 'open' ? '1' : undefined,
    status: name === 'verify' ? 'resolved' : name === 'closed' ? 'closed' : undefined,
  })
}
function start(which: string, bug?: Bug) {
  single.value = bug
  action.value = which
}
async function download() {
  error.value = null
  try {
    saveCSV(
      await call(
        api.GET('/api/projects/{project}/bugs-export', {
          params: { path: { project: project.value }, query: listQuery.value },
        }),
      ),
    )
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
      <Button variant="ghost" :aria-pressed="fullText" @click="fullText = !fullText">
        <span class="flex items-center gap-2"
          ><Rows3 v-if="fullText" :size="16" /><WrapText v-else :size="16" />{{
            fullText ? t('bugs.collapseAll') : t('bugs.expandAll')
          }}</span
        >
      </Button>
      <Button variant="ghost" @click="download"
        ><span class="flex items-center gap-2"
          ><Download :size="15" aria-hidden="true" />{{ t('bugs.export') }}</span
        ></Button
      >
      <Button v-if="canCreate" @click="showCreate = true"
        ><span class="flex items-center gap-1"
          ><Plus :size="17" aria-hidden="true" />{{ t('bugs.create') }}</span
        ></Button
      >
    </template>
    <template #filters>
      <FilterBar v-model:expanded="more" :clearable="filtered" @clear="clearFilters">
        <SearchField
          :model-value="filters.q"
          :label="t('bugs.search')"
          testid="bug-search"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="filters.status"
          data-testid="filter-status"
          :aria-label="t('bugs.status')"
          @update:model-value="setQuery({ status: $event || undefined, open: undefined })"
        >
          <option value="">{{ t('bugs.allStatus') }}</option>
          <option value="active">{{ t('bugs.statusValue.active') }}</option>
          <option value="resolved">{{ t('bugs.statusValue.resolved') }}</option>
          <option value="closed">{{ t('bugs.statusValue.closed') }}</option>
        </Select>
        <Select
          :model-value="filters.severity"
          data-testid="filter-severity"
          :aria-label="t('bugs.severity')"
          @update:model-value="setQuery({ severity: $event || undefined })"
        >
          <option value="">{{ t('bugs.allSeverity') }}</option>
          <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            {{ t(`bugs.severityLevel.${level}`) }}
          </option>
        </Select>
        <Select
          :model-value="filters.priority"
          data-testid="filter-priority"
          :aria-label="t('bugs.priority')"
          @update:model-value="setQuery({ priority: $event || undefined })"
        >
          <option value="">{{ t('bugs.allPriority') }}</option>
          <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            P{{ level }}
          </option>
        </Select>
        <button
          type="button"
          class="image-filter inline-flex h-[34px] items-center gap-1.5 rounded-md border border-line bg-white px-3 text-sm hover:border-primary"
          :aria-pressed="filters.hasImage === '1'"
          data-testid="filter-images"
          @click="setQuery({ hasImage: filters.hasImage === '1' ? undefined : '1' })"
        >
          <Images :size="15" aria-hidden="true" />{{ t('bugs.hasImage') }}
        </button>
        <template #more>
          <Select
            :model-value="filters.assignee"
            :aria-label="t('bugs.assignee')"
            @update:model-value="setQuery({ assignee: $event || undefined })"
          >
            <option value="">{{ t('bugs.allAssignee') }}</option>
            <option value="me">{{ t('bugs.mine') }}</option>
            <option
              v-for="member in people"
              :key="member.id"
              :value="member.agentId || member.userId"
            >
              {{ member.name }}
            </option>
          </Select>

          <Select
            :model-value="filters.kind"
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
            :model-value="filters.version"
            :aria-label="t('bugs.version')"
            @update:model-value="setQuery({ version: $event || undefined })"
          >
            <option value="">{{ t('bugs.allVersion') }}</option>
            <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
          <RequirementPicker
            id="filter-requirement"
            :project="project"
            :model-value="filters.requirement ?? ''"
            :placeholder="t('bugs.allRequirement')"
            @update:model-value="setQuery({ requirement: $event || undefined })"
          />
        </template>
      </FilterBar>
    </template>
    <template v-if="!more && extraFilters.length" #chips>
      <button
        v-for="key in extraFilters"
        :key="key"
        type="button"
        class="chip"
        @click="setQuery({ [key]: undefined })"
      >
        {{ t(`bugs.${key}`) }}{{ filterValue(key) }} ✕
      </button>
    </template>
    <template v-if="canCreate && picked.length" #batch>
      <span class="text-sm">{{ t('bugs.selected', { count: picked.length }) }}</span>
      <Button
        v-if="picked.every((b) => b.allowedActions.includes('assign'))"
        variant="ghost"
        @click="start('assign')"
        >{{ t('bugs.batchAssign') }}</Button
      >
      <Button
        v-if="picked.every((b) => b.allowedActions.includes('resolve'))"
        variant="ghost"
        @click="start('resolve')"
        >{{ t('bugs.batchResolve') }}</Button
      >
    </template>
    <Alert v-if="error && !showCreate">{{ plainError(t, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="rows.length === 0">
        <p>
          {{ filtered ? t('bugs.noMatch') : canCreate ? t('bugs.empty') : t('bugs.emptyQuiet') }}
        </p>
        <Button v-if="canCreate && !filtered" @click="showCreate = true">{{
          t('bugs.create')
        }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto rounded-lg border bg-white" data-testid="bug-list">
        <table class="list-table bug-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="fit p-2"></th>
              <SortHeader class="fit" :order="headerSort('number')" @sort="toggleSort('number')">
                {{ t('bugs.code') }}
              </SortHeader>
              <th data-primary class="primary p-2">{{ t('bugs.description') }}</th>
              <SortHeader
                class="fit"
                :order="headerSort('severity')"
                @sort="toggleSort('severity')"
              >
                {{ t('bugs.severity') }}
              </SortHeader>
              <SortHeader
                class="fit"
                :order="headerSort('priority')"
                @sort="toggleSort('priority')"
              >
                {{ t('bugs.priority') }}
              </SortHeader>
              <th class="fit p-2">{{ t('bugs.status') }}</th>
              <th class="fit p-2">{{ t('bugs.owner') }}</th>
              <th class="fit">{{ t('bugs.schedule') }}</th>
              <SortHeader
                class="fit"
                :order="headerSort('updated')"
                @sort="toggleSort('updated')"
                >{{ t('bugs.updated') }}</SortHeader
              >
              <th class="fit">{{ t('bugs.notes') }}</th>
              <th v-if="canCreate" class="fit">{{ t('bugs.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <BugLedgerRow
              v-for="item in rows"
              :key="item.id"
              v-model:selected="selected"
              v-model:draft="drafts[item.id]"
              :project="project"
              :item="item"
              :fresh="item.id === createdId"
              :writable="canCreate"
              :full-text="fullText"
              @action="start($event, item)"
            />
          </tbody>
        </table>
      </div>
    </AsyncState>
    <template v-if="pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="list?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
  </ListPage>

  <BugIntake
    v-if="canCreate"
    :key="project"
    v-model="showCreate"
    :project="project"
    :people="people"
    :versions="versions?.items ?? []"
    :initial-version="filters.version"
    :initial-requirement="filters.requirement"
    @created="createdId = $event"
  />

  <BugAction
    v-if="action"
    v-model="action"
    :project="project"
    :items="single ? [single] : picked"
    :batch="!single"
    :people="people"
    @saved="selected = []"
  />
</template>
<style scoped>
.filter-bar input[type='search'] {
  width: clamp(16rem, 25vw, 24rem);
}
.image-filter[aria-pressed='true'] {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-soft);
}
</style>
