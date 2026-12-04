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
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canWork, projectWritable } from '@/lib/phases'

const pageSize = 20
const kinds = ['payment', 'invoice', 'hardware', 'system', 'data', 'other'] as const
const statuses = ['waiting', 'received', 'developing', 'integrating', 'done', 'wont'] as const
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const showCreate = ref(false)
const picked = ref<string[]>([])
const form = reactive({
  name: '',
  party: '',
  contact: '',
  kind: 'payment',
  status: 'waiting',
  ownerId: '',
  needed: '',
  progress: '',
  verifyNote: '',
  skipReason: '',
  agreedOn: '',
})

const offset = computed(() => listOffset(route.query.offset))
const listQuery = computed(() => ({
  search: queryText(route.query.q) || undefined,
  kind: queryText(route.query.kind) || undefined,
  status: queryText(route.query.status) || undefined,
  owner: queryText(route.query.owner) || undefined,
  open: route.query.open === '1' ? '1' : undefined,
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
  queryKey: computed(() => ['projects', project.value, 'dependencies', listQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/dependencies', {
        params: { path: { project: project.value }, query: listQuery.value },
      }),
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
const rows = computed(() => list.value?.items ?? [])
const pager = computed(() => pagerState(offset.value, list.value?.total, pageSize))
const filtered = computed(() =>
  ['q', 'kind', 'status', 'owner', 'open'].some((key) => queryText(route.query[key]) !== ''),
)
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

function requirementCodes(links: { code: string }[]) {
  return links.map((link) => link.code).join(' ')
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

function toggleSort(key: string) {
  setQuery(nextSort(queryText(route.query.sort), queryText(route.query.order), key))
}

function headerSort(key: string) {
  return ariaSort(queryText(route.query.sort), queryText(route.query.order), key)
}

function kindLabel(value: string) {
  return kinds.includes(value as (typeof kinds)[number])
    ? t(`dependencies.kindValue.${value}`)
    : value
}

function statusLabel(value: string) {
  return statuses.includes(value as (typeof statuses)[number])
    ? t(`dependencies.statusValue.${value}`)
    : value
}

function openGap(status: string) {
  return status !== 'done' && status !== 'wont'
}

function clearList() {
  setQuery({ q: undefined, kind: undefined, status: undefined, owner: undefined, open: undefined })
}

function openCreate() {
  error.value = null
  form.name = ''
  form.party = ''
  form.contact = ''
  form.kind = 'payment'
  form.status = 'waiting'
  form.ownerId = ''
  form.needed = ''
  form.progress = ''
  form.verifyNote = ''
  form.skipReason = ''
  form.agreedOn = ''
  picked.value = []
  showCreate.value = true
}

function toggleCode(code: string) {
  picked.value = picked.value.includes(code)
    ? picked.value.filter((item) => item !== code)
    : [...picked.value, code]
}

async function createDependency() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/dependencies', {
        params: { path: { project: project.value } },
        body: {
          name: form.name,
          party: form.party,
          kind: form.kind,
          ...(form.contact ? { contact: form.contact } : {}),
          ...(form.status !== 'waiting' ? { status: form.status } : {}),
          ...(form.ownerId ? { ownerId: form.ownerId } : {}),
          ...(form.needed ? { needed: form.needed } : {}),
          ...(form.progress ? { progress: form.progress } : {}),
          ...(form.verifyNote ? { verifyNote: form.verifyNote } : {}),
          ...(form.skipReason ? { skipReason: form.skipReason } : {}),
          ...(form.agreedOn ? { agreedOn: form.agreedOn } : {}),
          ...(picked.value.length ? { requirements: picked.value } : {}),
        },
      }),
    )
    showCreate.value = false
    succeeded(translate('dependencies.created'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('dependencies.title')" :total="list?.total">
    <template #actions>
      <Button v-if="worker" data-testid="dep-create" @click="openCreate">{{
        t('dependencies.create')
      }}</Button>
    </template>
    <template #filters>
      <FilterBar @clear="clearList">
        <SearchField
          :model-value="queryText(route.query.q)"
          :label="t('dependencies.search')"
          testid="dep-search"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="queryText(route.query.kind)"
          data-testid="filter-kind"
          @update:model-value="setQuery({ kind: $event || undefined })"
        >
          <option value="">{{ t('dependencies.allKind') }}</option>
          <option v-for="kind in kinds" :key="kind" :value="kind">
            {{ t(`dependencies.kindValue.${kind}`) }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.status)"
          data-testid="filter-status"
          @update:model-value="setQuery({ status: $event || undefined })"
        >
          <option value="">{{ t('dependencies.allStatus') }}</option>
          <option v-for="status in statuses" :key="status" :value="status">
            {{ t(`dependencies.statusValue.${status}`) }}
          </option>
        </Select>
        <Select
          :model-value="queryText(route.query.owner)"
          data-testid="filter-owner"
          @update:model-value="setQuery({ owner: $event || undefined })"
        >
          <option value="">{{ t('dependencies.allOwner') }}</option>
          <option v-for="person in people" :key="person.userId" :value="person.userId">
            {{ person.name }}
          </option>
        </Select>
      </FilterBar>
    </template>
    <Alert v-if="error && !showCreate">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="rows.length === 0">
        <p>
          {{
            filtered
              ? t('dependencies.noMatch')
              : projectWritable(projectInfo?.status)
                ? t('dependencies.empty')
                : t('dependencies.emptyQuiet')
          }}
        </p>
        <Button v-if="worker && !filtered" @click="openCreate">{{
          t('dependencies.create')
        }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto" data-testid="dependency-list">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <SortHeader
                data-primary
                class="primary"
                :order="headerSort('name')"
                @sort="toggleSort('name')"
              >
                {{ t('dependencies.name') }}
              </SortHeader>
              <th class="cap cap-party p-2">{{ t('dependencies.party') }}</th>
              <th class="fit p-2">{{ t('dependencies.kind') }}</th>
              <th class="fit p-2">{{ t('dependencies.status') }}</th>
              <th class="fit p-2">{{ t('dependencies.agreed') }}</th>
              <th class="codes p-2">{{ t('dependencies.requirements') }}</th>
              <th class="fit p-2">{{ t('dependencies.owner') }}</th>
              <SortHeader class="fit" :order="headerSort('updated')" @sort="toggleSort('updated')">
                {{ t('dependencies.updated') }}
              </SortHeader>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in rows"
              :key="item.id"
              class="border-b"
              :class="{ 'text-danger': item.overdue }"
            >
              <td class="primary p-2">
                <RouterLink
                  :class="item.overdue ? 'text-danger' : 'text-primary'"
                  :to="`/projects/${project}/dependencies/${item.id}`"
                >
                  <span class="cell-clip" :title="item.name">{{ item.name }}</span>
                </RouterLink>
                <span v-if="item.needed" class="subline" :title="item.needed">{{
                  item.needed
                }}</span>
              </td>
              <td class="cap cap-party p-2">
                <span class="cell-clip" :title="item.party">{{ item.party }}</span>
              </td>
              <td class="fit p-2">{{ kindLabel(item.kind) }}</td>
              <td class="fit p-2">
                <span class="status" :data-status="item.status">
                  <StatusIcon :status="item.status" />
                  {{ statusLabel(item.status) }}
                </span>
              </td>
              <td class="fit p-2">
                <span v-if="openGap(item.status) && !item.agreedOn" class="cell-fit text-warning">{{
                  t('dependencies.unagreed')
                }}</span>
                <template v-else>
                  <span class="cell-fit">{{ item.agreedOn || '—' }}</span>
                  <span v-if="item.overdue" class="cell-fit text-danger" data-testid="dep-overdue">
                    {{ t('dependencies.overdue', { count: item.overdueDays }) }}
                  </span>
                </template>
              </td>
              <td class="codes p-2">
                <div
                  v-if="item.requirements.length > 2"
                  class="code-list"
                  :title="requirementCodes(item.requirements)"
                >
                  <span class="sr-only">{{ requirementCodes(item.requirements) }}</span>
                  <span class="code-token" aria-hidden="true">{{
                    item.requirements[0]?.code
                  }}</span>
                  <span class="code-more" aria-hidden="true"
                    >+{{ item.requirements.length - 1 }}</span
                  >
                </div>
                <div v-else class="code-list">
                  <span v-for="link in item.requirements" :key="link.code" class="code-token">{{
                    link.code
                  }}</span>
                </div>
              </td>
              <td class="fit p-2">
                <span
                  v-if="openGap(item.status) && !item.ownerName"
                  class="cell-fit text-warning"
                  >{{ t('dependencies.unassigned') }}</span
                >
                <template v-else>{{ item.ownerName }}</template>
              </td>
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

  <Sheet :open="showCreate" :title="t('dependencies.create')" @close="showCreate = false">
    <form
      id="create-dependency"
      class="grid gap-4"
      data-testid="dep-form"
      @submit.prevent="createDependency"
    >
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="dep-name">{{ t('dependencies.name') }}</Label>
      <Input id="dep-name" v-model="form.name" required data-testid="dep-name" />
      <Label for="dep-party">{{ t('dependencies.party') }}</Label>
      <Input id="dep-party" v-model="form.party" required data-testid="dep-party" />
      <Label for="dep-contact">{{ t('dependencies.contact') }}</Label>
      <Input id="dep-contact" v-model="form.contact" />
      <p class="text-xs text-muted">{{ t('dependencies.noPassword') }}</p>
      <Label for="dep-kind">{{ t('dependencies.kind') }}</Label>
      <Select id="dep-kind" v-model="form.kind">
        <option v-for="kind in kinds" :key="kind" :value="kind">
          {{ t(`dependencies.kindValue.${kind}`) }}
        </option>
      </Select>
      <Label for="dep-status">{{ t('dependencies.status') }}</Label>
      <Select id="dep-status" v-model="form.status">
        <option v-for="status in statuses" :key="status" :value="status">
          {{ t(`dependencies.statusValue.${status}`) }}
        </option>
      </Select>
      <Label v-if="form.status === 'done'" for="dep-verify">{{ t('dependency.verify') }}</Label>
      <Textarea v-if="form.status === 'done'" id="dep-verify" v-model="form.verifyNote" required />
      <Label v-if="form.status === 'wont'" for="dep-reason">{{ t('dependency.reason') }}</Label>
      <Textarea v-if="form.status === 'wont'" id="dep-reason" v-model="form.skipReason" required />
      <Label for="dep-agreed">{{ t('dependencies.agreed') }}</Label>
      <Input id="dep-agreed" v-model="form.agreedOn" type="date" data-testid="dep-agreed" />
      <Label for="dep-owner">{{ t('dependencies.owner') }}</Label>
      <Select id="dep-owner" v-model="form.ownerId">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="person in people" :key="person.userId" :value="person.userId">
          {{ person.name }}
        </option>
      </Select>
      <Label for="dep-needed">{{ t('dependencies.needed') }}</Label>
      <Textarea id="dep-needed" v-model="form.needed" />
      <Label for="dep-progress">{{ t('dependencies.progress') }}</Label>
      <Textarea id="dep-progress" v-model="form.progress" />
      <p class="text-sm font-medium">{{ t('dependencies.requirements') }}</p>
      <label v-for="item in requirements?.items ?? []" :key="item.id" class="flex gap-2 text-sm">
        <input
          type="checkbox"
          :checked="picked.includes(item.code)"
          @change="toggleCode(item.code)"
        />
        {{ item.code }} {{ item.name }}
      </label>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showCreate = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="create-dependency" data-testid="dep-save">{{
        t('dependencies.create')
      }}</Button>
    </template>
  </Sheet>
</template>
