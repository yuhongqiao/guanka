<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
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
import { errorText } from '@/lib/errors'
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
const searchText = ref(queryText(route.query.q))
const form = reactive({ name: '', version: '', ownerId: '', startsOn: '', endsOn: '' })

const pageNo = computed(() => {
  const value = Number(route.query.page)
  return Number.isInteger(value) && value > 0 ? value : 1
})
const listQuery = computed(() => ({
  search: queryText(route.query.q) || undefined,
  version: queryText(route.query.version) || undefined,
  status: queryText(route.query.status) || undefined,
  sort: queryText(route.query.sort) || 'number',
  order: queryText(route.query.order) || 'desc',
  limit: String(pageSize),
  offset: String((pageNo.value - 1) * pageSize),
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
const hasNext = computed(() => pageNo.value * pageSize < (list.value?.total ?? 0))
const filtered = computed(() =>
  ['q', 'version', 'status'].some((key) => queryText(route.query[key]) !== ''),
)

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
        <Input
          v-model="searchText"
          data-testid="run-search"
          :aria-label="t('test-runs.search')"
          @keydown.enter="setQuery({ q: searchText || undefined })"
        />
        <Button variant="ghost" @click="setQuery({ q: searchText || undefined })">{{
          t('test-runs.search')
        }}</Button>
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
        <Select
          :model-value="queryText(route.query.sort) || 'number'"
          data-testid="run-sort"
          :aria-label="t('test-runs.sort')"
          @update:model-value="setQuery({ sort: $event === 'number' ? undefined : $event })"
        >
          <option value="number">{{ t('test-runs.sortValue.number') }}</option>
          <option value="name">{{ t('test-runs.sortValue.name') }}</option>
          <option value="updated">{{ t('test-runs.sortValue.updated') }}</option>
        </Select>
        <Button
          variant="ghost"
          :aria-label="t('test-runs.sort')"
          @click="setQuery({ order: route.query.order === 'asc' ? 'desc' : 'asc' })"
        >
          {{ route.query.order === 'asc' ? '↑' : '↓' }}
        </Button>
      </FilterBar>
    </template>
    <Alert v-if="error && !showCreate">{{ errorText(translate, error) }}</Alert>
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
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2">{{ t('test-runs.code') }}</th>
              <th class="p-2">{{ t('test-runs.name') }}</th>
              <th class="p-2">{{ t('test-runs.version') }}</th>
              <th class="p-2">{{ t('test-runs.owner') }}</th>
              <th class="p-2">{{ t('test-runs.dates') }}</th>
              <th class="p-2">{{ t('test-runs.status') }}</th>
              <th class="p-2">{{ t('test-runs.progress') }}</th>
              <th class="p-2">{{ t('test-runs.passRate') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in rows" :key="item.id" class="border-b">
              <td class="p-2">
                <RouterLink
                  class="text-primary"
                  :to="`/projects/${project}/test-runs/${item.code}`"
                  >{{ item.code }}</RouterLink
                >
              </td>
              <td class="p-2">
                <span class="cell-clip" :title="item.name">{{ item.name }}</span>
              </td>
              <td class="p-2">{{ item.version }}</td>
              <td class="p-2">{{ item.ownerName }}</td>
              <td class="p-2">
                {{ item.startsOn || t('test-runs.noRate') }} –
                {{ item.endsOn || t('test-runs.noRate') }}
              </td>
              <td class="p-2">
                <span class="status" :data-status="item.status">
                  <StatusIcon :status="item.status" />
                  {{ t(`test-runs.statusValue.${item.status}`) }}
                </span>
              </td>
              <td class="p-2">{{ item.executed }}/{{ item.total }}</td>
              <td class="p-2">{{ rateText(item) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <template v-if="pageNo > 1 || hasNext" #pager>
      <Button
        variant="ghost"
        :disabled="pageNo <= 1"
        @click="setQuery({ page: pageNo > 2 ? String(pageNo - 1) : undefined }, false)"
        >{{ t('test-runs.prev') }}</Button
      >
      <Button
        variant="ghost"
        :disabled="!hasNext"
        @click="setQuery({ page: String(pageNo + 1) }, false)"
        >{{ t('test-runs.next') }}</Button
      >
    </template>
  </ListPage>

  <Sheet :open="showCreate" :title="t('test-runs.create')" @close="showCreate = false">
    <form id="create-run" class="grid gap-4" @submit.prevent="createRun">
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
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
