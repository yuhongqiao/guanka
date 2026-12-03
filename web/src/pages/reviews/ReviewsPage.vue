<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Select from '@/components/ui/select.vue'
import { showWhen } from '@/lib/date'
import { PHASES, projectWritable } from '@/lib/phases'

const pageSize = 20
const statuses = ['pending', 'passed', 'conditional', 'rejected', 'withdrawn'] as const
const sorts = ['created', 'version', 'phase', 'applicant', 'status'] as const

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const project = computed(() => String(route.params.project))

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

const q = computed(() => queryText(route.query.q))
const version = computed(() => queryText(route.query.version))
const phase = computed(() => queryText(route.query.phase))
const requirement = computed(() => queryText(route.query.requirement))
const status = computed(() => queryText(route.query.status))
const mine = computed(() => route.query.mine === '1')
const sort = computed(() =>
  sorts.includes(queryText(route.query.sort) as (typeof sorts)[number])
    ? queryText(route.query.sort)
    : 'created',
)
const order = computed(() => (queryText(route.query.order) === 'asc' ? 'asc' : 'desc'))
const offset = computed(() => {
  const n = Number(queryText(route.query.offset))
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0
})
const view = computed(() => {
  if (mine.value) return 'mine'
  if (status.value === 'pending') return 'pending'
  return 'all'
})
const filtered = computed(
  () =>
    q.value !== '' ||
    version.value !== '' ||
    phase.value !== '' ||
    requirement.value !== '' ||
    status.value !== '' ||
    mine.value,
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

function setView(next: string) {
  if (next === 'mine') setQuery({ mine: '1', status: undefined })
  else if (next === 'pending') setQuery({ status: 'pending', mine: undefined })
  else setQuery({ status: undefined, mine: undefined })
}

function clearFilters() {
  setQuery({
    q: undefined,
    version: undefined,
    phase: undefined,
    requirement: undefined,
    status: undefined,
    mine: undefined,
  })
}

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})

const {
  data: reviews,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'reviews',
    {
      version: version.value,
      phase: phase.value,
      requirement: requirement.value,
      status: status.value,
      mine: mine.value,
    },
  ]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: {
          path: { project: project.value },
          query: {
            version: version.value || undefined,
            phase: phase.value || undefined,
            requirement: requirement.value || undefined,
            status: status.value || undefined,
            mine: mine.value ? 'true' : undefined,
          },
        },
      }),
    ),
})

const rows = computed(() => {
  const needle = q.value.trim().toLowerCase()
  const items = (reviews.value?.items ?? []).filter((item) => {
    if (!needle) return true
    const phaseLabel = String(t(`phase.${item.phase}`)).toLowerCase()
    return (
      item.version.toLowerCase().includes(needle) ||
      item.phase.toLowerCase().includes(needle) ||
      phaseLabel.includes(needle) ||
      item.applicantName.toLowerCase().includes(needle)
    )
  })
  const dir = order.value === 'asc' ? 1 : -1
  const key = sort.value
  items.sort((a, b) => {
    const cmp =
      key === 'version'
        ? a.version.localeCompare(b.version)
        : key === 'phase'
          ? a.phase.localeCompare(b.phase)
          : key === 'applicant'
            ? a.applicantName.localeCompare(b.applicantName)
            : key === 'status'
              ? a.status.localeCompare(b.status)
              : String(a.createdAt).localeCompare(String(b.createdAt))
    return (cmp === 0 ? a.id.localeCompare(b.id) : cmp) * dir
  })
  return items
})
const pageRows = computed(() => rows.value.slice(offset.value, offset.value + pageSize))

const views = computed(() => [
  { id: 'all', label: t('reviews.all') },
  { id: 'pending', label: t('reviews.queue') },
  { id: 'mine', label: t('reviews.mine') },
])
</script>

<template>
  <ListPage
    :title="t('reviews.title')"
    :total="rows.length"
    :views="views"
    :view="view"
    @update:view="setView"
  >
    <template #filters>
      <FilterBar :clearable="filtered" @clear="clearFilters">
        <Input
          :model-value="q"
          name="q"
          :placeholder="t('reviews.search')"
          :aria-label="t('reviews.search')"
          @update:model-value="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="version"
          name="version"
          @update:model-value="setQuery({ version: $event || undefined })"
        >
          <option value="">{{ t('reviews.allVersion') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Select
          :model-value="phase"
          name="phase"
          @update:model-value="setQuery({ phase: $event || undefined })"
        >
          <option value="">{{ t('reviews.allPhase') }}</option>
          <option v-for="item in PHASES" :key="item" :value="item">{{ t(`phase.${item}`) }}</option>
        </Select>
        <template #more>
          <Input
            :model-value="requirement"
            name="requirement"
            :placeholder="t('reviews.requirement')"
            :aria-label="t('reviews.requirement')"
            @update:model-value="setQuery({ requirement: $event || undefined })"
          />
          <Select
            :model-value="status"
            name="status"
            @update:model-value="setQuery({ status: $event || undefined, mine: undefined })"
          >
            <option value="">{{ t('reviews.allStatus') }}</option>
            <option v-for="item in statuses" :key="item" :value="item">
              {{ t(`reviewStatus.${item}`) }}
            </option>
          </Select>
          <Select
            :model-value="`${sort}:${order}`"
            name="sort"
            @update:model-value="
              setQuery({
                sort: $event.startsWith('created') ? undefined : $event.split(':')[0],
                order: $event.endsWith(':asc') ? 'asc' : undefined,
              })
            "
          >
            <option v-for="item in sorts" :key="item" :value="`${item}:desc`">
              {{ t(`reviews.sort_${item}`) }} ↓
            </option>
            <option v-for="item in sorts" :key="`${item}-asc`" :value="`${item}:asc`">
              {{ t(`reviews.sort_${item}`) }} ↑
            </option>
          </Select>
        </template>
      </FilterBar>
    </template>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="rows.length === 0"
      @retry="refetch()"
    >
      <template #empty>
        <p>
          {{
            filtered
              ? t('reviews.noMatch')
              : projectWritable(projectInfo?.status)
                ? t('reviews.empty')
                : t('reviews.emptyQuiet')
          }}
        </p>
        <RouterLink
          v-if="!filtered && projectWritable(projectInfo?.status)"
          class="go-person"
          :to="`/projects/${project}`"
          >{{ t('board.request') }}</RouterLink
        >
      </template>
      <ul class="divide-y rounded-lg border border-line bg-white">
        <li v-for="item in pageRows" :key="item.id">
          <RouterLink class="block px-4 py-3" :to="`/projects/${project}/reviews/${item.id}`">
            <span class="font-medium">{{ item.version }} · {{ t(`phase.${item.phase}`) }}</span>
            <span class="status ml-2" :data-status="item.status">{{
              t(`reviewStatus.${item.status}`)
            }}</span>
            <span class="mt-1 block text-sm text-muted">
              <ActorName
                :name="item.applicantName"
                :kind="item.applicantKind"
                :owner="item.ownerName"
              />
              {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
    <template v-if="offset > 0 || rows.length > pageSize" #pager>
      <Button
        variant="ghost"
        type="button"
        :disabled="offset <= 0"
        @click="
          setQuery({ offset: offset - pageSize > 0 ? String(offset - pageSize) : undefined }, false)
        "
      >
        {{ t('nav.prev') }}
      </Button>
      <Button
        variant="ghost"
        type="button"
        :disabled="offset + pageSize >= rows.length"
        @click="setQuery({ offset: String(offset + pageSize) }, false)"
      >
        {{ t('nav.next') }}
      </Button>
    </template>
  </ListPage>
</template>
