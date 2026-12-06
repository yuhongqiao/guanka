<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import PhaseMark from '@/components/templates/PhaseMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'
import { succeeded } from '@/lib/toast'
import { PHASES, canWork, projectWritable } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const showMove = ref(false)
const showRegister = ref(false)
const selected = ref<string[]>([])
const target = ref('')
const moveReason = ref('')
const startNote = ref('')
const regName = ref('')
const regVersion = ref('')
const joinMode = ref<'' | 'change' | 'new'>('')
const joinReason = ref('')
const freshPlace = ref('')
const pageSize = 20

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

const filters = computed(() => ({
  q: queryText(route.query.q),
  version: queryText(route.query.version),
  phase: queryText(route.query.phase),
  priority: queryText(route.query.priority),
  ownerId: queryText(route.query.ownerId),
  sort: queryText(route.query.sort),
  order: queryText(route.query.order) === 'desc' ? 'desc' : 'asc',
}))
const offset = computed(() => listOffset(route.query.offset))
const filtered = computed(
  () =>
    filters.value.q !== '' ||
    filters.value.version !== '' ||
    filters.value.phase !== '' ||
    filters.value.priority !== '' ||
    filters.value.ownerId !== '',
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

function clearFilters() {
  setQuery({
    q: undefined,
    version: undefined,
    phase: undefined,
    priority: undefined,
    ownerId: undefined,
  })
}

function toggleSort(key: string) {
  setQuery(nextSort(filters.value.sort, queryText(route.query.order), key))
}

function headerSort(key: string) {
  return ariaSort(filters.value.sort, queryText(route.query.order), key)
}

function setOffset(next: number) {
  setQuery({ offset: next > 0 ? String(next) : undefined }, false)
}

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirements', route.query]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: {
          path: { project: project.value },
          query: {
            q: filters.value.q || undefined,
            version: filters.value.version || undefined,
            phase: filters.value.phase || undefined,
            priority: filters.value.priority || undefined,
            ownerId: filters.value.ownerId || undefined,
            sort: filters.value.sort || undefined,
            order: filters.value.sort ? filters.value.order : undefined,
            limit: String(pageSize),
            offset: offset.value ? String(offset.value) : undefined,
          },
        },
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
const openVersions = computed(() =>
  (versions.value?.items ?? []).filter((item) => item.status !== 'closed'),
)
const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const items = computed(() => page.value?.items ?? [])
const pager = computed(() => pagerState(offset.value, page.value?.total, pageSize))

function versionPassed(code: string) {
  if (!code) return false
  return (versions.value?.items ?? []).some((item) => item.code === code && item.requirementPassed)
}

const regPassed = computed(() => versionPassed(regVersion.value))
const freshVersions = computed(() =>
  openVersions.value.filter((item) => item.code !== regVersion.value && !item.requirementPassed),
)
const registerReady = computed(() => {
  if (regName.value.trim() === '') return false
  if (!regPassed.value) return true
  if (joinMode.value === 'change') return joinReason.value.trim() !== ''
  if (joinMode.value === 'new') return freshPlace.value !== ''
  return false
})
const moveNeedsReason = computed(() => {
  const leaving = items.value.some(
    (item) => selected.value.includes(item.code) && versionPassed(item.version),
  )
  return leaving || versionPassed(target.value)
})

function ownerName(id?: string) {
  return humans.value.find((item) => item.userId === id)?.name ?? ''
}

function phaseStatus(item: (typeof items.value)[number], phase: string) {
  return item.phases.find((row) => row.phase === phase)?.status ?? 'not_started'
}

function toggle(code: string, on: boolean) {
  selected.value = on ? [...selected.value, code] : selected.value.filter((item) => item !== code)
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

function openRegister() {
  regName.value = ''
  regVersion.value = ''
  joinMode.value = ''
  joinReason.value = ''
  freshPlace.value = ''
  error.value = null
  showRegister.value = true
}

function openMove() {
  moveReason.value = ''
  error.value = null
  showMove.value = true
}

async function register() {
  if (!registerReady.value) return
  error.value = null
  const placement: { version?: string; pool?: boolean; join?: string; reason?: string } = {}
  if (!regPassed.value) {
    if (regVersion.value) placement.version = regVersion.value
    else placement.pool = true
  } else if (joinMode.value === 'change') {
    placement.version = regVersion.value
    placement.join = 'change'
    placement.reason = joinReason.value.trim()
  } else if (freshPlace.value === 'pool') {
    placement.pool = true
    placement.join = 'new'
  } else {
    placement.version = freshPlace.value
    placement.join = 'new'
  }
  try {
    const created = await call(
      api.POST('/api/projects/{project}/requirements', {
        params: { path: { project: project.value } },
        body: { name: regName.value.trim(), priority: 'medium', ...placement },
      }),
    )
    showRegister.value = false
    succeeded(translate('done.registered', { code: created.code }))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function move() {
  if (moveNeedsReason.value && moveReason.value.trim() === '') return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/batch-move', {
        params: { path: { project: project.value } },
        body: {
          codes: selected.value,
          ...(target.value ? { version: target.value } : {}),
          ...(moveNeedsReason.value ? { reason: moveReason.value.trim() } : {}),
        },
      }),
    )
    showMove.value = false
    selected.value = []
    succeeded(translate('done.moved'))
    await refresh()
  } catch (err) {
    error.value = err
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
    await refresh()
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
          query: {
            q: filters.value.q || undefined,
            version: filters.value.version || undefined,
            phase: filters.value.phase || undefined,
            priority: filters.value.priority || undefined,
            ownerId: filters.value.ownerId || undefined,
          },
        },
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
</script>

<template>
  <ListPage :title="t('requirements.title')" :total="page?.total">
    <template #actions>
      <Button v-if="worker" @click="openRegister">{{ t('board.register') }}</Button>
      <Button variant="ghost" @click="download">{{ t('requirements.export') }}</Button>
    </template>
    <template #filters>
      <FilterBar :clearable="filtered" @clear="clearFilters">
        <SearchField
          :model-value="filters.q"
          :label="t('requirements.search')"
          @search="setQuery({ q: $event || undefined })"
        />
        <Select
          :model-value="filters.version"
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
    <template v-if="filtered" #chips>
      <button v-if="filters.q" type="button" class="chip" @click="setQuery({ q: undefined })">
        {{ filters.q }} ✕
      </button>
      <button
        v-if="filters.version"
        type="button"
        class="chip"
        @click="setQuery({ version: undefined })"
      >
        {{ filters.version }} ✕
      </button>
      <button
        v-if="filters.phase"
        type="button"
        class="chip"
        @click="setQuery({ phase: undefined })"
      >
        {{ t(`phase.${filters.phase}`) }} ✕
      </button>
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
        {{ ownerName(filters.ownerId) || filters.ownerId }} ✕
      </button>
    </template>
    <template v-if="worker && selected.length" #batch>
      <span class="text-sm">{{ t('nav.selected', { count: selected.length }) }}</span>
      <Button variant="ghost" @click="startNext">{{ t('scope.startNext') }}</Button>
      <Button variant="ghost" @click="openMove">{{ t('requirements.move') }}</Button>
    </template>
    <Alert v-if="error && !showMove && !showRegister">{{ plainError(translate, error) }}</Alert>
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
            projectWritable(projectInfo?.status)
              ? t('requirements.empty')
              : t('requirements.emptyQuiet')
          }}
        </p>
        <Button v-if="worker" @click="openRegister">{{ t('board.register') }}</Button>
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
                  type="checkbox"
                  :aria-label="item.code"
                  :checked="selected.includes(item.code)"
                  @change="toggle(item.code, ($event.target as HTMLInputElement).checked)"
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
                <span class="cell-clip" :title="item.name">{{ item.name }}</span>
              </td>
              <td class="fit p-2">{{ item.version || t('requirements.pool') }}</td>
              <td class="fit p-2">
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
              </td>
              <td v-for="phase in PHASES" :key="phase" class="fit p-2">
                <PhaseMark :status="phaseStatus(item, phase)" :label="t(`phase.${phase}`)" />
              </td>
              <td class="fit p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="fit p-2">{{ ownerName(item.ownerId) || t('states.none') }}</td>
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
    <Dialog :open="showMove" :title="t('requirements.move')" @close="showMove = false">
      <form id="move-requirements" class="space-y-3" @submit.prevent="move">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="move-version">{{ t('requirements.version') }}</Label>
        <Select id="move-version" v-model="target">
          <option value="">{{ t('requirements.pool') }}</option>
          <option v-for="item in openVersions" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <template v-if="moveNeedsReason">
          <Label for="move-reason">{{ t('scope.reason') }}</Label>
          <Textarea id="move-reason" v-model="moveReason" rows="2" />
        </template>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="showMove = false">{{
          t('actions.cancel')
        }}</Button>
        <Button
          type="submit"
          form="move-requirements"
          :disabled="moveNeedsReason && moveReason.trim() === ''"
          >{{ t('requirements.move') }}</Button
        >
      </template>
    </Dialog>
    <Dialog :open="showRegister" :title="t('board.register')" @close="showRegister = false">
      <form id="register-requirement" class="space-y-3" @submit.prevent="register">
        <Label for="reg-name">{{ t('board.name') }}</Label>
        <Input id="reg-name" v-model="regName" required />
        <Label for="reg-version">{{ t('requirements.version') }}</Label>
        <Select id="reg-version" v-model="regVersion">
          <option value="">{{ t('requirements.pool') }}</option>
          <option v-for="item in openVersions" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <fieldset v-if="regPassed" data-testid="join-choice" class="space-y-2 text-sm">
          <legend>{{ t('scope.join') }}</legend>
          <label class="flex items-center gap-2">
            <input v-model="joinMode" type="radio" name="join-mode" value="change" />
            {{ t('scope.change') }}
          </label>
          <label class="flex items-center gap-2">
            <input v-model="joinMode" type="radio" name="join-mode" value="new" />
            {{ t('scope.fresh') }}
          </label>
        </fieldset>
        <template v-if="regPassed && joinMode === 'change'">
          <Label for="join-reason">{{ t('scope.reason') }}</Label>
          <Textarea id="join-reason" v-model="joinReason" rows="2" />
        </template>
        <template v-if="regPassed && joinMode === 'new'">
          <Label for="fresh-place">{{ t('scope.place') }}</Label>
          <Select id="fresh-place" v-model="freshPlace">
            <option value="">{{ t('scope.choose') }}</option>
            <option value="pool">{{ t('scope.pool') }}</option>
            <option v-for="item in freshVersions" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </template>
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="showRegister = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="register-requirement" :disabled="!registerReady">{{
          t('board.register')
        }}</Button>
      </template>
    </Dialog>
  </ListPage>
</template>
