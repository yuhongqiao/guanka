<script setup lang="ts">
import QuickPhase from '@/pages/requirements/QuickPhase.vue'
import RequirementMetaLine from '@/components/RequirementMetaLine.vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { api, ApiError, call } from '@/api/client'
import RequirementLifecycle from '@/pages/requirements/RequirementLifecycle.vue'
import SearchField from '@/components/SearchField.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import RequirementIntake from '@/components/RequirementIntake.vue'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import { showWhen } from '@/lib/date'
import { canManageProject, plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import MoveRequirements from '@/pages/requirements/MoveRequirements.vue'
import { useProjectLists, useListAddress } from '@/lib/work-list'
import { canPlanRequirements, projectWritable } from '@/lib/phases'

type Requirement = components['schemas']['Requirement']

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const showCreate = ref(false)
const { filters, selected, setQuery, clearFilters } = useListAddress(['q'])
const search = computed(() => filters.value.q?.trim().toLowerCase() ?? '')
const dragging = ref('')
const { projectInfo, versions, people } = useProjectLists(project)
const worker = computed(
  () =>
    projectWritable(projectInfo.value?.status) && canPlanRequirements(projectInfo.value?.myRole),
)
const {
  data: backlog,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'backlog']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/backlog', { params: { path: { project: project.value } } }),
    ),
})
const items = computed(() => {
  const all = backlog.value?.items ?? []
  return search.value
    ? all.filter(
        (item) =>
          item.code.toLowerCase().includes(search.value) ||
          item.name.toLowerCase().includes(search.value),
      )
    : all
})
watch(items, (rows) => {
  if (selected.value.length)
    selected.value = selected.value.filter((code) => rows.some((row) => row.code === code))
})
const owners = computed(
  () => new Map(people.value.filter((m) => m.kind === 'human').map((m) => [m.userId, m.name])),
)
function requirementPhase(item: Requirement) {
  return item.phases.find((phase) => phase.phase === 'requirement')?.status ?? 'not_started'
}

async function refresh() {
  await queryClient.invalidateQueries({
    queryKey: ['projects', project.value],
    predicate: (q) =>
      ['backlog', 'requirements', 'requirement', 'board', 'activity'].includes(
        String(q.queryKey[2]),
      ),
  })
}

async function rank(code: string, index: number) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/rank', {
        params: { path: { project: project.value, req: code } },
        body: { index },
      }),
    )
    succeeded(translate('done.moved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function drop(index: number) {
  const code = dragging.value
  dragging.value = ''
  if (worker.value && !search.value && code) void rank(code, index)
}

async function savePoints(item: Requirement, event: Event) {
  const input = event.target as HTMLInputElement
  const raw = input.value
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: item.code } },
        body: {
          rowVersion: item.rowVersion,
          ...(raw === '' ? { clearPoints: true } : { storyPoints: Number(raw) }),
        },
      }),
    )
    succeeded(translate('actions.saved'))
    await refresh()
  } catch (err) {
    input.value = String(item.storyPoints ?? '')
    if (err instanceof ApiError && err.code === 'CONFLICT') await refetch()
    error.value = err
  }
}
</script>

<template>
  <ListPage
    :title="t('requirements.title')"
    :total="backlog ? items.length : undefined"
    :views="[
      { id: 'all', label: t('requirements.allItems') },
      { id: 'pool', label: t('backlog.title') },
      { id: 'closed', label: t('requirements.closed') },
      ...(canManageProject(projectInfo) || projectInfo?.myRole === 'manager'
        ? [{ id: 'trash', label: t('requirements.trash') }]
        : []),
    ]"
    view="pool"
    @update:view="
      $event !== 'pool' &&
      router.push({
        name: 'requirements',
        params: { project },
        query: { state: $event === 'all' ? undefined : $event },
      })
    "
  >
    <template #filters>
      <FilterBar :clearable="!!filters.q" @clear="clearFilters">
        <SearchField
          :model-value="filters.q"
          :label="t('requirements.search')"
          @search="setQuery({ q: $event || undefined })"
        />
        <span class="text-xs text-muted">{{ t('backlog.hint') }}</span>
      </FilterBar>
    </template>
    <template v-if="worker" #actions>
      <Button @click="showCreate = true">{{ t('board.register') }}</Button>
    </template>
    <template v-if="worker && selected.length" #batch>
      <span class="text-sm">{{ t('nav.selected', { count: selected.length }) }}</span>
      <MoveRequirements
        v-model="selected"
        pool
        :project="project"
        :versions="versions?.items ?? []"
        :items="items"
      />
    </template>
    <Alert v-if="error && !showCreate">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="items.length === 0">
        <p>
          {{
            search
              ? t('requirements.noMatch')
              : projectWritable(projectInfo?.status)
                ? t('backlog.empty')
                : t('backlog.emptyQuiet')
          }}
        </p>
        <Button v-if="worker" @click="showCreate = true">{{ t('board.register') }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto rounded-lg border bg-white">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="fit p-2"></th>
              <th class="fit p-2">{{ t('backlog.sort') }}</th>
              <th class="fit p-2">{{ t('board.requirement') }}</th>
              <th data-primary class="primary p-2">{{ t('board.name') }}</th>
              <th class="fit p-2">{{ t('priority.label') }}</th>
              <th class="fit p-2">{{ t('requirement.points') }}</th>
              <th class="fit head-wrap p-2">{{ t('backlog.phase') }}</th>
              <th class="fit p-2">{{ t('requirement.owner') }}</th>
              <th class="fit p-2">{{ t('backlog.registered') }}</th>
              <th v-if="worker" class="fit p-2"></th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(item, index) in items"
              :key="item.code"
              class="border-b"
              :class="{ 'is-dragging': dragging === item.code }"
              :draggable="worker && !search"
              @dragend="dragging = ''"
              @dragstart="dragging = item.code"
              @dragover.prevent
              @drop="drop(index)"
            >
              <td class="fit p-2">
                <input
                  v-if="worker"
                  v-model="selected"
                  type="checkbox"
                  :aria-label="item.code"
                  :value="item.code"
                />
              </td>
              <td class="fit p-2">{{ search ? item.sortOrder + 1 : index + 1 }}</td>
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
                <RequirementMetaLine :item="item" />
                <span
                  v-if="item.changeSource || item.relation === 'change' || item.appended"
                  class="pill mt-1"
                  data-tone="blocked"
                  >{{ t('requirements.changed') }}</span
                >
              </td>
              <td class="fit p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="fit p-2">
                <Input
                  v-if="worker"
                  class="w-20"
                  type="number"
                  min="0"
                  step="0.5"
                  :name="`points-${item.code}`"
                  :model-value="item.storyPoints == null ? '' : String(item.storyPoints)"
                  @change="savePoints(item, $event)"
                />
                <span v-else>{{ item.storyPoints ?? t('states.none') }}</span>
              </td>
              <td class="fit p-2">
                <StatusMark
                  :status="requirementPhase(item)"
                  :label="t(`status.${requirementPhase(item)}`)"
                />
              </td>
              <td class="fit p-2">{{ owners.get(item.ownerId) || t('states.none') }}</td>
              <td class="fit p-2">
                {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
              </td>
              <td v-if="worker" class="fit p-2">
                <QuickPhase
                  v-if="item.quickTarget"
                  :people="people"
                  :project="project"
                  :item="item"
                  :versions="versions?.items"
                  :manager="projectInfo?.myRole === 'manager'"
                />
                <Button
                  class="cell-fit"
                  variant="ghost"
                  :disabled="!!search || index === 0"
                  @click="rank(item.code, index - 1)"
                >
                  {{ t('backlog.rankUp') }}
                </Button>
                <Button
                  class="cell-fit"
                  variant="ghost"
                  :disabled="!!search || index === items.length - 1"
                  @click="rank(item.code, index + 1)"
                >
                  {{ t('backlog.rankDown') }}
                </Button>
                <span v-if="item.allowedActions?.length" class="ml-2 inline-flex gap-2">
                  <RequirementLifecycle :key="item.rowVersion" :project="project" :item="item" />
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <RequirementIntake
      v-if="worker"
      :key="project"
      v-model="showCreate"
      unscheduled
      :project="project"
      :manager="projectInfo?.myRole === 'manager'"
      :versions="versions?.items"
      @registered="router.push(`/projects/${project}/requirements/${$event}`)"
    />
  </ListPage>
</template>
