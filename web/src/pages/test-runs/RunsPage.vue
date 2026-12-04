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
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { activeSort, ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'
import { succeeded } from '@/lib/toast'
import { canWork, projectWritable } from '@/lib/phases'

const pageSize = 20
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const showCreate = ref(false)
const form = reactive({ name: '', version: '', ownerId: '', startsOn: '', endsOn: '' })

const offset = computed(() => listOffset(route.query.offset))
const listQuery = computed(() => ({
  search: queryText(route.query.q) || undefined,
  version: queryText(route.query.version) || undefined,
  status: queryText(route.query.status) || undefined,
  sort: queryText(route.query.sort) || 'number',
  order: queryText(route.query.order) || 'desc',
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
  queryKey: computed(() => ['projects', project.value, 'test-runs', listQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/test-runs', {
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
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)
const rows = computed(() => list.value?.items ?? [])
const pager = computed(() => pagerState(offset.value, list.value?.total, pageSize))
const filtered = computed(() =>
  ['q', 'version', 'status'].some((key) => queryText(route.query[key]) !== ''),
)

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

function rateText(row: {
  passed: number
  failed: number
  passRate: number
  skipped: number
  pending: number
}) {
  const rate = row.passed + row.failed === 0 ? t('test-runs.noRate') : `${row.passRate}%`
  return String(t('test-runs.rateDetail', { rate, skipped: row.skipped, pending: row.pending }))
}

function openCreate() {
  error.value = null
  form.name = ''
  form.version = ''
  form.ownerId = ''
  form.startsOn = ''
  form.endsOn = ''
  showCreate.value = true
}

async function createRun() {
  error.value = null
  try {
    const created = await call(
      api.POST('/api/projects/{project}/test-runs', {
        params: { path: { project: project.value } },
        body: {
          name: form.name,
          version: form.version,
          ownerId: form.ownerId || undefined,
          startsOn: form.startsOn || undefined,
          endsOn: form.endsOn || undefined,
        },
      }),
    )
    showCreate.value = false
    succeeded(translate('test-runs.created'))
    await invalidateProject(project.value)
    await router.push(`/projects/${project.value}/test-runs/${created.code}`)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('test-runs.title')" :total="list?.total">
    <template #actions>
      <Button v-if="worker" @click="openCreate">{{ t('test-runs.create') }}</Button>
    </template>
    <template #filters>
      <FilterBar>
        <SearchField
          :model-value="queryText(route.query.q)"
          :label="t('test-runs.search')"
          testid="run-search"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="queryText(route.query.version)"
          data-testid="filter-version"
          @update:model-value="setQuery({ version: $event || undefined })"
        >
          <option value="">{{ t('test-runs.allVersion') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.status)"
          data-testid="filter-status"
          @update:model-value="setQuery({ status: $event || undefined })"
        >
          <option value="">{{ t('test-runs.allStatus') }}</option>
          <option value="not_started">{{ t('test-runs.statusValue.not_started') }}</option>
          <option value="in_progress">{{ t('test-runs.statusValue.in_progress') }}</option>
          <option value="completed">{{ t('test-runs.statusValue.completed') }}</option>
        </Select>
      </FilterBar>
    </template>
    <Alert v-if="error && !showCreate">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="rows.length === 0">
        <p>
          {{
            filtered
              ? t('test-runs.noMatch')
              : projectWritable(projectInfo?.status)
                ? t('test-runs.empty')
                : t('test-runs.emptyQuiet')
          }}
        </p>
        <Button v-if="worker && !filtered" @click="openCreate">{{ t('test-runs.create') }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto" data-testid="run-list">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <SortHeader class="fit" :order="headerSort('number')" @sort="toggleSort('number')">
                {{ t('test-runs.code') }}
              </SortHeader>
              <SortHeader
                data-primary
                class="primary"
                :order="headerSort('name')"
                @sort="toggleSort('name')"
              >
                {{ t('test-runs.name') }}
              </SortHeader>
              <th class="fit p-2">{{ t('test-runs.version') }}</th>
              <th class="fit p-2">{{ t('test-runs.owner') }}</th>
              <th class="fit p-2">{{ t('test-runs.dates') }}</th>
              <th class="fit p-2">{{ t('test-runs.status') }}</th>
              <th class="fit p-2">{{ t('test-runs.progress') }}</th>
              <th class="fit p-2">{{ t('test-runs.passRate') }}</th>
              <SortHeader class="fit" :order="headerSort('updated')" @sort="toggleSort('updated')">
                {{ t('test-runs.updated') }}
              </SortHeader>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in rows" :key="item.id" class="border-b">
              <td class="fit p-2">
                <RouterLink
                  class="cell-fit text-primary"
                  :to="`/projects/${project}/test-runs/${item.code}`"
                  >{{ item.code }}</RouterLink
                >
              </td>
              <td class="primary p-2">
                <span class="cell-clip" :title="item.name">{{ item.name }}</span>
              </td>
              <td class="fit p-2">{{ item.version }}</td>
              <td class="fit p-2">{{ item.ownerName }}</td>
              <td class="fit p-2">
                <template v-if="item.startsOn || item.endsOn">
                  {{ item.startsOn || t('test-runs.noRate') }} –
                  {{ item.endsOn || t('test-runs.noRate') }}
                </template>
                <template v-else>{{ t('test-runs.noRate') }}</template>
              </td>
              <td class="fit p-2">
                <span class="status" :data-status="item.status">
                  <StatusIcon :status="item.status" />
                  {{ t(`test-runs.statusValue.${item.status}`) }}
                </span>
              </td>
              <td class="fit p-2">{{ item.executed }}/{{ item.total }}</td>
              <td class="fit p-2">{{ rateText(item) }}</td>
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
        :total="list?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
  </ListPage>

  <Sheet :open="showCreate" :title="t('test-runs.create')" @close="showCreate = false">
    <form id="create-run" class="grid gap-4" @submit.prevent="createRun">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="run-name">{{ t('test-runs.name') }}</Label>
      <Input id="run-name" v-model="form.name" required data-testid="run-name" />
      <Label for="run-version">{{ t('test-runs.version') }}</Label>
      <Select id="run-version" v-model="form.version" required data-testid="run-version">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }}
        </option>
      </Select>
      <Label for="run-owner">{{ t('test-runs.owner') }}</Label>
      <Select id="run-owner" v-model="form.ownerId" data-testid="run-owner">
        <option value="">{{ t('test-runs.me') }}</option>
        <option v-for="person in people" :key="person.userId" :value="person.userId">
          {{ person.name }}
        </option>
      </Select>
      <Label for="run-start">{{ t('test-runs.startsOn') }}</Label>
      <Input id="run-start" v-model="form.startsOn" type="date" />
      <Label for="run-end">{{ t('test-runs.endsOn') }}</Label>
      <Input id="run-end" v-model="form.endsOn" type="date" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="create-run" data-testid="run-save">{{
        t('test-runs.create')
      }}</Button>
    </template>
  </Sheet>
</template>
