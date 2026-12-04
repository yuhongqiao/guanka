<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import CredentialList from '@/components/credentials/CredentialList.vue'
import AsyncState from '@/components/AsyncState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import SortHeader from '@/components/SortHeader.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { shortCommit } from '@/lib/commit'
import { activeSort, ariaSort, listOffset, nextSort, pagerState } from '@/lib/list-query'
import { plainError } from '@/lib/errors'
import { projectWritable } from '@/lib/phases'
import { succeeded } from '@/lib/toast'
import { safeHref } from '@/lib/href'

const pageSize = 20
const purposes = ['development', 'test', 'acceptance', 'production'] as const
const results = ['success', 'failed', 'rolled_back'] as const
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const envOpen = ref(false)
const editingId = ref('')
const rowVersion = ref(1)
const deployOpen = ref(false)

const envForm = reactive({ name: '', purpose: 'test', url: '', note: '', ownerId: '' })
const deploy = reactive({
  environmentId: '',
  version: '',
  commit: '',
  result: 'success',
  note: '',
  deployedAt: '',
  requirements: [] as string[],
})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: environments,
  isPending: envPending,
  error: envError,
  refetch: refetchEnv,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'environments']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/environments', {
        params: { path: { project: project.value } },
      }),
    ),
})
const offset = computed(() => listOffset(route.query.offset))
const releaseQuery = computed(() => ({
  environmentId: queryText(route.query.environment) || undefined,
  version: queryText(route.query.version) || undefined,
  search: queryText(route.query.q) || undefined,
  sort: queryText(route.query.sort) || undefined,
  order: queryText(route.query.order) || undefined,
  limit: String(pageSize),
  offset: String(offset.value),
}))
const {
  data: deployments,
  isPending: deployPending,
  error: deployError,
  refetch: refetchDeploy,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'deployments', releaseQuery.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/deployments', {
        params: { path: { project: project.value }, query: releaseQuery.value },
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

const pending = computed(() => envPending.value || deployPending.value)
const failed = computed(() => envError.value ?? deployError.value)
const rows = computed(() => environments.value?.items ?? [])
const releases = computed(() => deployments.value?.items ?? [])
const releaseFiltered = computed(() =>
  ['q', 'environment', 'version'].some((key) => queryText(route.query[key]) !== ''),
)
const releasePager = computed(() => pagerState(offset.value, deployments.value?.total, pageSize))
const manager = computed(
  () => projectWritable(projectInfo.value?.status) && projectInfo.value?.myRole === 'manager',
)
const canDeploy = computed(() => rows.value.some((item) => item.allowedActions.includes('deploy')))
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)
const versionRequirements = computed(() =>
  (requirements.value?.items ?? []).filter((item) => item.version === deploy.version),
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
  return activeSort(queryText(route.query.sort), queryText(route.query.order), 'time', 'desc')
}

function toggleSort(key: string) {
  const current = currentSort()
  setQuery(nextSort(current.sort, current.order, key))
}

function headerSort(key: string) {
  const current = currentSort()
  return ariaSort(current.sort, current.order, key)
}

watch(
  () =>
    [
      deployOpen.value,
      deploy.version,
      deploy.environmentId,
      requirements.value?.total ?? 0,
    ] as const,
  ([open, version, environmentId, total], previous) => {
    if (!open) return
    const justOpened = !previous || previous[0] !== true
    const versionChanged = !previous || previous[1] !== version
    const environmentChanged = !previous || previous[2] !== environmentId
    const arrived = (previous?.[3] ?? 0) === 0 && total > 0
    if (justOpened || versionChanged || environmentChanged || arrived)
      deploy.requirements = passedCodes(version)
  },
)

function passedCodes(version: string) {
  if (!version) return []
  const purpose = rows.value.find((item) => item.id === deploy.environmentId)?.purpose
  const phase = purpose === 'production' ? 'testing' : 'development'
  return (requirements.value?.items ?? [])
    .filter((item) => item.version === version)
    .filter((item) => item.phases.some((row) => row.phase === phase && row.status === 'passed'))
    .map((item) => item.code)
}

function named(group: 'purposes' | 'results', value?: string) {
  if (!value) return ''
  const known = { purposes, results }[group]
  return (known as readonly string[]).includes(value) ? t(`environments.${group}.${value}`) : value
}

function retry() {
  void refetchEnv()
  void refetchDeploy()
}

function openCreate() {
  error.value = null
  editingId.value = ''
  envForm.name = ''
  envForm.purpose = 'test'
  envForm.url = ''
  envForm.note = ''
  envForm.ownerId = ''
  envOpen.value = true
}

function openEdit(item: (typeof rows.value)[number]) {
  error.value = null
  editingId.value = item.id
  rowVersion.value = item.rowVersion
  envForm.name = item.name
  envForm.purpose = item.purpose
  envForm.url = item.url
  envForm.note = item.note
  envForm.ownerId = item.ownerId ?? ''
  envOpen.value = true
}

async function saveEnvironment() {
  error.value = null
  try {
    if (editingId.value) {
      await call(
        api.PATCH('/api/projects/{project}/environments/{environmentId}', {
          params: { path: { project: project.value, environmentId: editingId.value } },
          body: {
            name: envForm.name,
            purpose: envForm.purpose,
            url: envForm.url,
            note: envForm.note,
            ownerId: envForm.ownerId,
            rowVersion: rowVersion.value,
          },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/environments', {
          params: { path: { project: project.value } },
          body: {
            name: envForm.name,
            purpose: envForm.purpose,
            url: envForm.url,
            note: envForm.note,
            ...(envForm.ownerId ? { ownerId: envForm.ownerId } : {}),
          },
        }),
      )
    }
    const wasEdit = editingId.value !== ''
    envOpen.value = false
    succeeded(wasEdit ? translate('actions.saved') : translate('environments.created'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function openDeploy() {
  error.value = null
  deploy.environmentId = rows.value[0]?.id ?? ''
  deploy.version = versions.value?.items[0]?.code ?? ''
  deploy.commit = ''
  deploy.result = 'success'
  deploy.note = ''
  deploy.deployedAt = ''
  deployOpen.value = true
}

function toggleCode(code: string) {
  deploy.requirements = deploy.requirements.includes(code)
    ? deploy.requirements.filter((item) => item !== code)
    : [...deploy.requirements, code]
}

async function recordDeployment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/deployments', {
        params: { path: { project: project.value } },
        body: {
          environmentId: deploy.environmentId,
          commit: deploy.commit,
          result: deploy.result,
          requirements: [...deploy.requirements],
          ...(deploy.version ? { version: deploy.version } : {}),
          ...(deploy.note ? { note: deploy.note } : {}),
          ...(deploy.deployedAt ? { deployedAt: deploy.deployedAt } : {}),
        },
      }),
    )
    deployOpen.value = false
    succeeded(translate('environments.recorded'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <div>
    <header class="mb-4 flex items-center justify-between gap-3">
      <h1 class="text-xl font-semibold text-ink">{{ t('environments.title') }}</h1>
      <div class="flex gap-2">
        <Button v-if="canDeploy" data-testid="env-deploy" @click="openDeploy">{{
          t('environments.record')
        }}</Button>
        <Button v-if="manager" variant="ghost" data-testid="env-create" @click="openCreate">{{
          t('environments.create')
        }}</Button>
      </div>
    </header>
    <AsyncState :pending="pending" :error="failed" @retry="retry">
      <EmptyState v-if="rows.length === 0">
        <p>
          {{
            projectWritable(projectInfo?.status)
              ? t('environments.empty')
              : t('environments.emptyQuiet')
          }}
        </p>
        <Button v-if="manager" data-testid="env-create-empty" @click="openCreate">{{
          t('environments.create')
        }}</Button>
      </EmptyState>
      <div v-else class="grid gap-4 md:grid-cols-2">
        <article
          v-for="env in rows"
          :key="env.id"
          class="rounded-lg border border-line bg-white p-5"
          data-testid="env-card"
        >
          <div class="flex items-start justify-between gap-3">
            <div>
              <h2 class="font-medium">{{ env.name }}</h2>
              <p class="text-sm text-muted">{{ named('purposes', env.purpose) }}</p>
            </div>
            <Button
              v-if="env.allowedActions.includes('edit')"
              variant="ghost"
              data-testid="env-edit"
              @click="openEdit(env)"
              >{{ t('environments.edit') }}</Button
            >
          </div>
          <p class="mt-3 text-sm">
            <a v-if="safeHref(env.url)" :href="safeHref(env.url)" data-testid="env-url">{{
              env.url
            }}</a>
            <span v-else>{{ env.url || t('states.none') }}</span>
          </p>
          <p v-if="env.note" class="mt-2 whitespace-pre-wrap text-sm" data-testid="env-note">
            {{ env.note }}
          </p>
          <p class="mt-2 text-sm text-muted">
            {{ t('environments.current') }}
            {{ env.deployedVersion || t('states.none') }}
            <span v-if="env.deployedCommit">{{ env.deployedCommit }}</span>
          </p>
          <p class="text-sm text-muted">
            {{ t('environments.last') }}
            <template v-if="env.lastDeployedAt">
              {{ showWhen(env.lastDeployedAt, new Date(), t('time.yesterday')) }}
              {{ named('results', env.lastResult) }}
            </template>
            <template v-else>{{ t('states.none') }}</template>
          </p>
          <p class="text-sm text-muted">
            {{ t('environments.owner') }} {{ env.ownerName || t('states.none') }}
          </p>
          <section class="mt-4 border-t border-line pt-3">
            <CredentialList
              :project="project"
              :parent-name="env.name"
              parent="environment"
              :heading="t('environments.credentials')"
              :credentials="env.credentials"
              :can-create="env.allowedActions.includes('credential')"
              :empty-text="t('environments.credentialsEmpty')"
              :environment-id="env.id"
            />
          </section>
        </article>
      </div>
      <section class="mt-8" data-testid="env-releases">
        <h2 class="font-medium">{{ t('environments.releases') }}</h2>
        <FilterBar class="mt-2">
          <SearchField
            :model-value="queryText(route.query.q)"
            :label="t('environments.search')"
            testid="release-search"
            @search="setQuery({ q: $event || undefined })"
          />
          <Select
            :model-value="queryText(route.query.environment)"
            data-testid="release-environment"
            @update:model-value="setQuery({ environment: $event || undefined })"
          >
            <option value="">{{ t('environments.allEnvironments') }}</option>
            <option v-for="env in rows" :key="env.id" :value="env.id">{{ env.name }}</option>
          </Select>
          <Select
            :model-value="queryText(route.query.version)"
            data-testid="release-version"
            @update:model-value="setQuery({ version: $event || undefined })"
          >
            <option value="">{{ t('environments.allVersions') }}</option>
            <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </FilterBar>
        <p v-if="releases.length === 0" class="mt-2 text-sm text-muted">
          {{
            releaseFiltered ? t('environments.releasesNoMatch') : t('environments.releasesEmpty')
          }}
        </p>
        <div v-else class="mt-2 overflow-x-auto rounded-lg border border-line bg-white">
          <table class="list-table w-full text-sm">
            <thead>
              <tr class="border-b text-left text-muted">
                <SortHeader
                  class="fit font-medium"
                  :order="headerSort('time')"
                  @sort="toggleSort('time')"
                >
                  {{ t('environments.time') }}
                </SortHeader>
                <SortHeader
                  class="cap cap-env font-medium"
                  :order="headerSort('environment')"
                  @sort="toggleSort('environment')"
                >
                  {{ t('environments.environment') }}
                </SortHeader>
                <th class="fit p-2 font-medium">{{ t('environments.version') }}</th>
                <th class="fit p-2 font-medium">{{ t('environments.commit') }}</th>
                <th class="fit p-2 font-medium">{{ t('environments.actor') }}</th>
                <th class="fit p-2 font-medium">{{ t('environments.result') }}</th>
                <th data-primary class="primary p-2 font-medium">
                  {{ t('environments.requirements') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in releases" :key="row.id" class="border-b">
                <td class="fit p-2">
                  {{ showWhen(row.deployedAt, new Date(), t('time.yesterday')) }}
                </td>
                <td class="cap cap-env p-2">
                  <span class="cell-clip" :title="row.environment">{{ row.environment }}</span>
                </td>
                <td class="fit p-2">{{ row.version || t('states.none') }}</td>
                <td class="fit p-2">
                  <span class="commit-ref" data-testid="release-commit" :title="row.commit">{{
                    shortCommit(row.commit)
                  }}</span>
                </td>
                <td class="fit p-2">
                  <ActorName
                    :name="row.actorName ?? ''"
                    :kind="row.actorKind"
                    :owner="row.actorOwner"
                  />
                </td>
                <td class="fit p-2">{{ named('results', row.result) }}</td>
                <td class="primary p-2">
                  <span v-if="row.requirements.length === 0">{{ t('states.none') }}</span>
                  <div v-else class="code-list">
                    <RouterLink
                      v-for="item in row.requirements"
                      :key="item.code"
                      class="code-token underline"
                      :to="`/projects/${project}/requirements/${item.code}`"
                      >{{ item.code }}</RouterLink
                    >
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <ListPager
          v-if="releasePager.visible"
          class="mt-3"
          :offset="offset"
          :total="deployments?.total"
          :page-size="pageSize"
          @update:offset="setOffset"
        />
      </section>
    </AsyncState>

    <Sheet
      :open="envOpen"
      :title="editingId ? t('environments.edit') : t('environments.create')"
      @close="envOpen = false"
    >
      <form
        id="env-form"
        class="grid gap-3"
        data-testid="env-form"
        @submit.prevent="saveEnvironment"
      >
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="env-name">{{ t('environments.name') }}</Label>
        <Input id="env-name" v-model="envForm.name" required data-testid="env-name" />
        <Label for="env-purpose">{{ t('environments.purpose') }}</Label>
        <Select id="env-purpose" v-model="envForm.purpose">
          <option v-for="item in purposes" :key="item" :value="item">
            {{ named('purposes', item) }}
          </option>
        </Select>
        <Label for="env-url">{{ t('environments.url') }}</Label>
        <Input id="env-url" v-model="envForm.url" data-testid="env-url-input" />
        <p class="text-xs text-muted">{{ t('environments.urlHint') }}</p>
        <Label for="env-note">{{ t('environments.note') }}</Label>
        <Textarea id="env-note" v-model="envForm.note" rows="3" />
        <p class="text-xs text-muted">{{ t('environments.noteHint') }}</p>
        <Label for="env-owner">{{ t('environments.owner') }}</Label>
        <Select id="env-owner" v-model="envForm.ownerId">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="person in people" :key="person.id" :value="person.userId">
            {{ person.name }}
          </option>
        </Select>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="envOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="env-form">{{
          editingId ? t('actions.save') : t('environments.create')
        }}</Button>
      </template>
    </Sheet>

    <Sheet :open="deployOpen" :title="t('environments.record')" @close="deployOpen = false">
      <form
        id="deploy-form"
        class="grid gap-3"
        data-testid="deploy-form"
        @submit.prevent="recordDeployment"
      >
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="deploy-env">{{ t('environments.environment') }}</Label>
        <Select id="deploy-env" v-model="deploy.environmentId" data-testid="deploy-env">
          <option v-for="env in rows" :key="env.id" :value="env.id">{{ env.name }}</option>
        </Select>
        <Label for="deploy-version">{{ t('environments.version') }}</Label>
        <Select id="deploy-version" v-model="deploy.version" data-testid="deploy-version">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Label for="deploy-commit">{{ t('environments.commit') }}</Label>
        <Input id="deploy-commit" v-model="deploy.commit" required data-testid="deploy-commit" />
        <Label for="deploy-at">{{ t('environments.when') }}</Label>
        <Input
          id="deploy-at"
          v-model="deploy.deployedAt"
          type="datetime-local"
          data-testid="deploy-at"
        />
        <p class="text-xs text-muted">{{ t('environments.whenHint') }}</p>
        <Label for="deploy-result">{{ t('environments.result') }}</Label>
        <Select id="deploy-result" v-model="deploy.result">
          <option v-for="item in results" :key="item" :value="item">
            {{ named('results', item) }}
          </option>
        </Select>
        <p class="text-sm font-medium">{{ t('environments.requirements') }}</p>
        <p class="text-xs text-muted">{{ t('environments.requirementsHint') }}</p>
        <label
          v-for="item in versionRequirements"
          :key="item.code"
          class="flex items-center gap-2 text-sm"
        >
          <input
            type="checkbox"
            :data-testid="`deploy-req-${item.code}`"
            :checked="deploy.requirements.includes(item.code)"
            @change="toggleCode(item.code)"
          />
          {{ item.code }} {{ item.name }}
        </label>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="deployOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="deploy-form">{{ t('environments.record') }}</Button>
      </template>
    </Sheet>
  </div>
</template>
