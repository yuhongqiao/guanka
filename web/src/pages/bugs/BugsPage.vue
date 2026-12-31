<script setup lang="ts">
import { ArrowLeft, Download, Images, Plus, Rows3, Settings, WrapText } from '@lucide/vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import BugModuleSettings from './BugModuleSettings.vue'
import { useBugModules } from './bug-modules'
import BugLedgerRow from './BugLedgerRow.vue'
import BugIntake from './BugIntake.vue'
import RequirementPicker from './RequirementPicker.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortButton from '@/components/SortButton.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Select from '@/components/ui/select.vue'
import BugAction from './BugAction.vue'
import BugReleaseDialog from './BugReleaseDialog.vue'
import { useListAddress, useProjectLists, useQuickEntry, saveCSV } from '@/lib/work-list'
import { showDateTime } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { canReportBug, projectWritable } from '@/lib/phases'

type Bug = components['schemas']['Bug']
const route = useRoute()
const router = useRouter()
const trash = computed(() => route.query.trash === '1')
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
    'confirmation',
    'fixedVersion',
    'release',
    'releaseEnvironment',
    'resolver',
    'severity',
    'priority',
    'kind',
    'assignee',
    'reporter',
    'version',
    'requirement',
    'moduleId',
    'open',
    'hasImage',
  ],
  'created',
  'desc',
)
const createdOrder = computed(() => headerSort('created'))
function sortCreated() {
  setQuery({ sort: 'created', order: createdOrder.value === 'descending' ? 'asc' : 'desc' })
}
const {
  data: modules,
  error: moduleError,
  refetch: reloadModules,
} = useBugModules(() => project.value)
const settings = ref(false)
const activeModule = computed(() =>
  modules.value?.items.find((item) => item.id === filters.value.moduleId),
)
function chooseModule(id?: string) {
  setQuery({ moduleId: id || undefined })
}
watch(project, () => {
  action.value = ''
  settings.value = false
})
const { data: environments } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'environments']),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/environments', {
        params: { path: { project: project.value } },
        signal,
      }),
    ),
  enabled: computed(() => !trash.value),
})
const { projectInfo, people, versions } = useProjectLists(
  project,
  computed(
    () =>
      more.value ||
      showCreate.value ||
      action.value === 'assign' ||
      !!filters.value.resolver ||
      !!(filters.value.assignee && filters.value.assignee !== 'me'),
  ),
  computed(
    () =>
      more.value || showCreate.value || action.value === 'resolve' || action.value === 'release',
  ),
)
const extraKeys = [
  'assignee',
  'resolver',
  'kind',
  'version',
  'fixedVersion',
  'requirement',
] as const
const extraFilters = computed(() =>
  extraKeys.filter(
    (key) => filters.value[key] && !(key === 'assignee' && filters.value.assignee === 'me'),
  ),
)
function filterValue(key: (typeof extraKeys)[number]) {
  const value = filters.value[key]
  let label = value
  if (key === 'assignee' || key === 'resolver')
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
    trash: trash.value || undefined,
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
          query: { ...listQuery.value, ...paging.value, ledger: !trash.value },
        },
        signal,
      }),
    ),
})
const rows = computed(() => list.value?.items ?? [])
const picked = computed(() => rows.value.filter((b) => selected.value.includes(b.code)))
const batchActions = computed(() => [
  { id: 'assign', label: t('bugs.batchAssign') },
  { id: 'edit', label: t('bugs.batchEdit') },
  { id: 'resolve', label: t('bugs.batchResolve') },
  { id: 'release', label: t('bugs.recordRelease') },
  { id: 'close', label: t('bugs.batchClose') },
  { id: 'reactivate', label: t('bugs.batchReactivate') },
])
const available = computed(() =>
  batchActions.value.filter((a) => picked.value.every((b) => b.allowedActions.includes(a.id))),
)
const selectable = computed(() =>
  rows.value
    .filter((b) => batchActions.value.some((a) => b.allowedActions.includes(a.id)))
    .map((b) => b.code),
)
const allChecked = computed(
  () =>
    selectable.value.length > 0 && selectable.value.every((code) => selected.value.includes(code)),
)
function setStatus(status: string) {
  const detailed = status === 'pending' || status === 'confirmed'
  setQuery({
    status: detailed ? 'active' : status || undefined,
    confirmation: detailed ? status : undefined,
    open: undefined,
  })
}
const releaseViews = ['waiting', 'verifiable', 'preproduction']
const bugViews = computed(() =>
  [
    'all',
    'mine',
    'reported',
    'open',
    'verify',
    ...releaseViews,
    'closed',
    ...(canCreate.value || trash.value ? ['trash'] : []),
  ].map((id) => ({
    id,
    label: t(`bugs.${id}`),
  })),
)
const viewId = computed(() => {
  if (trash.value) return 'trash'
  if (releaseViews.includes(filters.value.release ?? '')) return filters.value.release
  const { assignee, reporter, status, open } = filters.value
  if (assignee === 'me') return 'mine'
  if (reporter === 'me') return 'reported'
  if (status === 'closed') return 'closed'
  if (status === 'resolved') return 'verify'
  if (open === '1') return 'open'
  return status ? '' : 'all'
})
function exitTrash() {
  const back = router.options.history.state.back
  if (
    typeof back === 'string' &&
    back.split('?')[0] === route.path &&
    !router.resolve(back).query.trash
  ) {
    router.back()
  } else void router.replace({ query: { size: route.query.size } })
}
function shortcut(name: string) {
  if (name === 'trash') {
    if (!trash.value)
      void router.push({
        query: { size: route.query.size, trash: '1', sort: 'updated', order: 'desc' },
      })
    return
  }
  if (name === 'all') {
    if (trash.value) void router.replace({ query: { size: route.query.size } })
    else if (filters.value.moduleId)
      setQuery({
        assignee: undefined,
        release: undefined,
        releaseEnvironment: undefined,
        reporter: undefined,
        open: undefined,
        status: undefined,
        confirmation: undefined,
      })
    else clearFilters()
    return
  }
  setQuery({
    trash: undefined,
    ...(trash.value ? { sort: undefined, order: undefined } : {}),
    assignee: name === 'mine' ? 'me' : undefined,
    release: releaseViews.includes(name) ? name : undefined,
    releaseEnvironment: name === 'preproduction' ? undefined : filters.value.releaseEnvironment,
    reporter: name === 'reported' ? 'me' : undefined,
    open: name === 'open' ? '1' : undefined,
    confirmation: undefined,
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
    <template v-if="trash" #actions>
      <Button variant="ghost" @click="exitTrash"
        ><span class="flex items-center gap-1"
          ><ArrowLeft :size="15" />{{ t('bugs.returnList') }}</span
        ></Button
      >
    </template>
    <template v-else #actions>
      <Button v-if="moduleError" variant="ghost" @click="reloadModules()">{{
        t('bugs.retryModules')
      }}</Button>
      <Button v-if="modules?.canManage" variant="ghost" @click="settings = true">
        <span class="flex items-center gap-2"
          ><Settings :size="16" />{{ t('bugs.moduleSettings') }}</span
        >
      </Button>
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
          v-if="!trash && (modules?.items.length || filters.moduleId)"
          :model-value="filters.moduleId"
          :aria-label="t('bugs.module')"
          :title="activeModule?.name"
          class="module-filter truncate"
          :class="{ 'module-selected': filters.moduleId }"
          @update:model-value="chooseModule"
        >
          <option value="">{{ t('bugs.allModules') }}</option>
          <option
            v-if="filters.moduleId && filters.moduleId !== 'none' && !activeModule"
            :value="filters.moduleId"
            disabled
          >
            {{
              modules
                ? t('bugs.moduleMissing')
                : moduleError
                  ? t('bugs.module')
                  : t('states.loading')
            }}
          </option>
          <option v-for="item in modules?.items" :key="item.id" :value="item.id">
            {{ item.name }}
          </option>
          <option value="none">{{ t('bugs.unclassified') }}</option>
        </Select>
        <Select
          :model-value="filters.confirmation || filters.status"
          data-testid="filter-status"
          :aria-label="t('bugs.status')"
          @update:model-value="setStatus"
        >
          <option value="">{{ t('bugs.allStatus') }}</option>
          <option value="active">{{ t('bugs.statusValue.active') }}</option>
          <option v-if="!trash" value="pending">{{ t('bugs.pending') }}</option>
          <option v-if="!trash" value="confirmed">{{ t('bugs.confirmed') }}</option>
          <option value="resolved">{{ t('bugs.statusValue.resolved') }}</option>
          <option value="closed">{{ t('bugs.statusValue.closed') }}</option>
        </Select>
        <Select
          v-if="!trash"
          :model-value="filters.release"
          :aria-label="t('bugs.release')"
          data-testid="release-filter"
          @update:model-value="
            setQuery({
              release: $event || undefined,
              releaseEnvironment: $event === 'unnecessary' ? undefined : filters.releaseEnvironment,
            })
          "
        >
          <option value="">{{ t('bugs.allReleases') }}</option>
          <option
            v-for="state in ['published', 'unpublished', 'unnecessary', ...releaseViews]"
            :key="state"
            :value="state"
          >
            {{ t(`bugs.${state}`) }}
          </option>
        </Select>
        <Select
          v-if="!trash"
          :model-value="filters.releaseEnvironment"
          :aria-label="t('bugs.environmentFilter')"
          data-testid="release-env-filter"
          class="max-w-44"
          @update:model-value="
            setQuery({
              releaseEnvironment: $event || undefined,
              release: filters.release === 'unnecessary' ? undefined : filters.release,
            })
          "
        >
          <option value="">{{ t('bugs.allEnvironments') }}</option>
          <option v-for="env in environments?.items" :key="env.id" :value="env.id">
            {{ env.name }}
          </option>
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
            :model-value="filters.resolver"
            :aria-label="t('bugs.resolver')"
            @update:model-value="setQuery({ resolver: $event || undefined })"
          >
            <option value="">{{ t('bugs.allResolvers') }}</option>
            <option
              v-for="member in people"
              :key="member.id"
              :value="member.agentId || member.userId"
            >
              {{ member.name }}
            </option>
          </Select>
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
          <Select
            :model-value="filters.fixedVersion"
            :aria-label="t('bugs.fixedVersion')"
            @update:model-value="setQuery({ fixedVersion: $event || undefined })"
          >
            <option value="">{{ t('bugs.allFixes') }}</option>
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
        v-for="option in available"
        :key="option.id"
        variant="ghost"
        @click="start(option.id)"
        >{{ option.label }}</Button
      >
      <span v-if="!available.length" class="text-sm text-muted">{{ t('bugs.mixed') }}</span>
      <Button variant="ghost" @click="selected = []">{{ t('bugs.clearSelection') }}</Button>
    </template>
    <p v-if="trash && projectInfo?.myRole !== 'manager'" class="text-sm text-muted">
      {{ t('bugs.trashOwn') }}
    </p>
    <Alert v-if="error && !showCreate">{{ plainError(t, error) }}</Alert>
    <div class="bug-ledger min-w-0">
      <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
        <EmptyState v-if="rows.length === 0">
          <p>
            {{
              filtered
                ? t('bugs.noMatch')
                : trash
                  ? t('bugs.trashEmpty')
                  : canCreate
                    ? t('bugs.empty')
                    : t('bugs.emptyQuiet')
            }}
          </p>
          <Button v-if="canCreate && !filtered && !trash" @click="showCreate = true">{{
            t('bugs.create')
          }}</Button>
        </EmptyState>
        <div
          v-else-if="trash"
          class="overflow-x-auto rounded-lg border bg-white"
          data-testid="bug-trash"
        >
          <table class="list-table w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="fit p-2">{{ t('bugs.code') }}</th>
                <th class="primary p-2">{{ t('bugs.name') }}</th>
                <th class="fit p-2">{{ t('bugs.status') }}</th>
                <th class="fit p-2">{{ t('bugs.reporter') }}</th>
                <SortHeader
                  class="fit"
                  :order="headerSort('updated')"
                  @sort="toggleSort('updated')"
                  >{{ t('bugs.deletedAt') }}</SortHeader
                >
                <th class="fit p-2">{{ t('bugs.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in rows" :key="item.id" class="border-b">
                <td class="fit p-2 text-muted">{{ item.code }}</td>
                <td class="primary p-2">
                  <span class="cell-clip" :title="item.title">{{ item.title }}</span>
                </td>
                <td class="fit p-2">{{ t(`bugs.statusValue.${item.status}`) }}</td>
                <td class="fit p-2">{{ item.reporterName }}</td>
                <td class="fit p-2 text-muted">{{ showDateTime(item.updatedAt) }}</td>
                <td class="fit p-2">
                  <button
                    v-if="item.allowedActions.includes('restore')"
                    type="button"
                    class="text-primary hover:underline"
                    @click="start('restore', item)"
                  >
                    {{ t('bug.restore') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="overflow-x-auto rounded-lg border bg-white" data-testid="bug-list">
          <table class="list-table bug-table w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="fit p-2">
                  <input
                    v-if="canCreate && selectable.length"
                    type="checkbox"
                    :aria-label="t('bugs.selectPage')"
                    :checked="allChecked"
                    :indeterminate="picked.length > 0 && !allChecked"
                    @change="selected = allChecked ? [] : [...selectable]"
                  />
                </th>
                <SortHeader class="fit" :order="headerSort('number')" @sort="toggleSort('number')">
                  {{ t('bugs.code') }}
                </SortHeader>
                <th data-primary class="primary p-2">{{ t('bugs.description') }}</th>
                <th class="fit min-w-12 text-center">{{ t('bugs.images') }}</th>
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
                <SortHeader class="fit" :order="headerSort('status')" @sort="toggleSort('status')">
                  {{ t('bugs.status') }}
                </SortHeader>
                <th class="fit">{{ t('bugs.release') }}</th>
                <th class="fit" :aria-sort="createdOrder">
                  <div class="person-date">
                    <span>{{ t('bugs.creator') }}</span>
                    <SortButton :order="createdOrder" @sort="sortCreated">
                      {{ t('bugs.createdDate') }}
                    </SortButton>
                  </div>
                </th>
                <th class="fit">
                  <div class="person-date">
                    <span>{{ t('bugs.owner') }}</span>
                    <span>{{ t('bugs.schedule') }}</span>
                  </div>
                </th>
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
                :selectable="selectable.includes(item.code)"
                :full-text="fullText"
                :release-environment="filters.releaseEnvironment"
                @module="chooseModule(filters.moduleId === $event ? undefined : $event)"
                @action="start($event, item)"
              />
            </tbody>
          </table>
        </div>
      </AsyncState>
    </div>
    <ListPager
      :offset="offset"
      :total="list?.total"
      :page-size="pageSize"
      @update:offset="setOffset"
    />
  </ListPage>

  <BugModuleSettings
    v-if="settings && modules?.canManage"
    :key="project"
    :project="project"
    :items="modules.items"
    @close="settings = false"
    @removed="filters.moduleId === $event && chooseModule()"
  />
  <BugIntake
    v-if="canCreate"
    :key="project"
    v-model="showCreate"
    :project="project"
    :people="people"
    :versions="versions?.items ?? []"
    :initial-module="!modules && filters.moduleId !== 'none' ? filters.moduleId : activeModule?.id"
    :initial-version="filters.version"
    :initial-requirement="filters.requirement"
    @created="createdId = $event"
  />

  <BugReleaseDialog
    v-if="action === 'release' || action === 'history'"
    :project="project"
    :items="single ? [single] : picked"
    :history="action === 'history'"
    :environment="filters.releaseEnvironment"
    :versions="versions?.items"
    @close="action = ''"
    @saved="selected = []"
  />
  <BugAction
    v-else-if="action"
    v-model="action"
    :project="project"
    :items="single ? [single] : picked"
    :versions="versions?.items"
    :modules="modules?.items"
    :batch="!single"
    :people="people"
    @saved="selected = []"
  />
</template>
<style scoped>
.filter-bar input[type='search'] {
  width: clamp(16rem, 25vw, 24rem);
}
.filter-bar .module-filter {
  max-width: 10rem;
}
.bug-ledger {
  container: ledger / inline-size;
}
.bug-ledger :deep(table.list-table.bug-table :is(th, td)) {
  padding-inline: 7px;
}
.bug-ledger :deep(.person-date) {
  display: grid;
  grid-template-columns: 4.75rem 5.75rem;
  align-items: center;
  gap: 2px 0.75rem;
}
@container ledger (max-width: 1320px) {
  .bug-ledger :deep(.person-date) {
    grid-template-columns: auto;
  }
}
@container ledger (max-width: 1190px) {
  .bug-ledger :deep(table.list-table.bug-table :is(th, td)) {
    padding-inline: 4px;
  }
  .bug-ledger :deep(.note) {
    width: 5.5rem;
  }
  .bug-ledger :deep(th[aria-sort='none'] .sort-mark) {
    display: none;
  }
}
@container ledger (max-width: 1100px) {
  .bug-ledger :deep(.bug-actions) {
    display: grid;
    grid-template-columns: repeat(2, auto);
    justify-items: center;
    gap: 4px 8px;
  }
  .bug-ledger :deep(.reactivate) {
    grid-row: 1;
    grid-column: 1 / -1;
  }
  .bug-ledger :deep(.bug-thumbnails) {
    max-width: 5.25rem;
  }
  .bug-ledger :deep(.ledger-date) {
    font-size: 12px;
  }
}
.module-selected,
.image-filter[aria-pressed='true'] {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background-color: var(--color-primary-soft);
}
</style>
