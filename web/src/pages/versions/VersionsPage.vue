<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { planDay, showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { PHASES, projectWritable } from '@/lib/phases'
import type { components } from '@/api/schema'

type Version = components['schemas']['Version']

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const draftCode = ref('')
const draftScope = ref('')
const editing = ref('')
const creating = ref(false)
const historyCode = ref('')
const scope = ref('')
const reason = ref('')
const dates = reactive<Record<string, string>>({})
const createDates = reactive<Record<string, string>>({})
const closing = ref<Version | null>(null)
const moveTarget = ref('')
const moveReason = ref('')

const { data: projectInfo, isFetched: projectFetched } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: code.value } } })),
})
const {
  data: versions,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: code.value } } }),
    ),
})
const manager = computed(
  () => projectWritable(projectInfo.value?.status) && projectInfo.value?.myRole === 'manager',
)
const {
  data: closeReqs,
  isPending: closePending,
  isFetching: closeFetching,
  error: closeLoadError,
  refetch: refetchClose,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'requirements', 'close-check']),
  enabled: computed(() => closing.value != null),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: { path: { project: code.value } },
      }),
    ),
})
const unfinished = computed(() => {
  const version = closing.value?.code
  if (!version) return []
  return (closeReqs.value?.items ?? [])
    .filter((item) => item.version === version && item.currentPhase !== '')
    .map((item) => ({
      code: item.code,
      name: item.name,
      phase: item.currentPhase,
      status: item.phases.find((row) => row.phase === item.currentPhase)?.status ?? '',
    }))
})
const moveChoices = computed(() =>
  (versions.value?.items ?? []).filter(
    (item) => item.status === 'open' && item.code !== closing.value?.code,
  ),
)
const closeBlocked = computed(
  () =>
    closing.value == null ||
    closePending.value ||
    closeFetching.value ||
    closeLoadError.value != null ||
    unfinished.value.length > 0,
)
const editingItem = computed(() =>
  (versions.value?.items ?? []).find((item) => item.code === editing.value),
)
const {
  data: changes,
  isLoading: historyPending,
  error: historyError,
  refetch: refetchHistory,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'plan-changes', historyCode.value]),
  enabled: computed(() => historyCode.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions/{version}/plan-changes', {
        params: { path: { project: code.value, version: historyCode.value } },
      }),
    ),
})

function canEdit(item: Version) {
  return item.allowedActions?.includes('edit') === true || manager.value
}

function scopeFrom(change: { fromVersion?: string; fromKind?: string; archiveChange?: boolean }) {
  if (change.fromVersion) return change.fromVersion
  if (change.archiveChange) return t('requirements.archive')
  if (change.fromKind === 'new') return t('versions.registered')
  return t('requirements.pool')
}

function openCreate() {
  draftCode.value = ''
  draftScope.value = ''
  for (const phase of PHASES) createDates[phase] = ''
  creating.value = true
}

watch(
  [() => route.query.create, projectFetched],
  () => {
    if (route.query.create !== '1' || !projectFetched.value) return
    if (manager.value) openCreate()
    const query = { ...route.query }
    delete query.create
    void router.replace({ query })
  },
  { immediate: true },
)

function edit(item: Version) {
  editing.value = item.code
  scope.value = item.scope
  reason.value = ''
  for (const phase of PHASES)
    dates[phase] = item.phases.find((row) => row.phase === phase)?.plannedOn ?? ''
}

async function create() {
  error.value = null
  const planned: Record<string, string> = {}
  for (const phase of PHASES) planned[phase] = createDates[phase] ?? ''
  try {
    await call(
      api.POST('/api/projects/{project}/versions', {
        params: { path: { project: code.value } },
        body: {
          code: draftCode.value,
          ...(draftScope.value ? { scope: draftScope.value } : {}),
          dates: planned,
        },
      }),
    )
    const made = draftCode.value
    draftCode.value = ''
    draftScope.value = ''
    creating.value = false
    succeeded(translate('versions.created', { code: made }))
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}

function askClose(item: Version) {
  closing.value = item
  moveTarget.value = ''
  moveReason.value = ''
  error.value = null
}

async function moveUnfinished() {
  const item = closing.value
  if (!item || !moveTarget.value || !moveReason.value.trim() || unfinished.value.length === 0)
    return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/batch-move', {
        params: { path: { project: code.value } },
        body: {
          version: moveTarget.value,
          codes: unfinished.value.map((row) => row.code),
          reason: moveReason.value.trim(),
        },
      }),
    )
    moveReason.value = ''
    await refetchClose()
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}

async function confirmClose() {
  const item = closing.value
  if (!item || closeBlocked.value) return
  await setStatus(item, 'closed')
  if (!error.value) closing.value = null
}

async function setStatus(item: Version, status: string) {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/versions/{version}', {
        params: { path: { project: code.value, version: item.code } },
        body: { status },
      }),
    )
    succeeded(
      status === 'closed'
        ? translate('versions.closedDone', { code: item.code })
        : translate('actions.saved'),
    )
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}

async function save(item: Version) {
  error.value = null
  const planned: Record<string, string> = {}
  for (const phase of PHASES) planned[phase] = dates[phase] ?? ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/versions/{version}', {
        params: { path: { project: code.value, version: item.code } },
        body: {
          scope: scope.value,
          status: item.status,
          dates: planned,
          ...(reason.value.trim() ? { reason: reason.value.trim() } : {}),
        },
      }),
    )
    editing.value = ''
    succeeded(translate('actions.saved'))
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('versions.title')" :total="versions?.total">
    <template #actions>
      <Button v-if="manager" @click="openCreate">{{ t('versions.create') }}</Button>
    </template>
    <Sheet :open="creating" :title="t('versions.create')" @close="creating = false">
      <form id="create-version" class="grid gap-3" @submit.prevent="create">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <div>
          <Label for="version-code">{{ t('versions.code') }}</Label>
          <Input id="version-code" v-model="draftCode" class="mt-1" required />
        </div>
        <div>
          <Label for="version-scope">{{ t('versions.scope') }}</Label>
          <Textarea id="version-scope" v-model="draftScope" class="mt-1" rows="2" />
        </div>
        <p class="text-sm font-medium">{{ t('versions.dates') }}</p>
        <div class="grid gap-2 sm:grid-cols-2">
          <label v-for="phase in PHASES" :key="phase" class="text-sm">
            {{ t(`phase.${phase}`) }}
            <Input v-model="createDates[phase]" type="date" class="mt-1" />
          </label>
        </div>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="creating = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="create-version">{{ t('versions.create') }}</Button>
      </template>
    </Sheet>
    <Alert v-if="error && !creating && !editingItem && !closing">{{
      plainError(translate, error)
    }}</Alert>
    <Sheet :open="editingItem != null" :title="t('versions.edit')" @close="editing = ''">
      <div v-if="editingItem" class="grid gap-3">
        <Label :for="`scope-${editingItem.code}`">{{ t('versions.scope') }}</Label>
        <Textarea :id="`scope-${editingItem.code}`" v-model="scope" rows="3" />
        <p class="text-sm font-medium">{{ t('versions.dates') }}</p>
        <div class="grid gap-2 sm:grid-cols-2">
          <label v-for="phase in PHASES" :key="phase" class="text-sm">
            {{ t(`phase.${phase}`) }}
            <Input v-model="dates[phase]" type="date" class="mt-1" />
          </label>
        </div>
        <Label for="version-reason">{{ t('versions.reason') }}</Label>
        <Textarea id="version-reason" v-model="reason" rows="2" />
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </div>
      <template v-if="editingItem" #footer>
        <Button variant="ghost" type="button" @click="editing = ''">{{
          t('actions.cancel')
        }}</Button>
        <Button type="button" @click="save(editingItem)">{{ t('actions.save') }}</Button>
      </template>
    </Sheet>
    <Dialog
      :open="closing != null"
      :title="closing ? translate('versions.confirmTitle', { code: closing.code }) : ''"
      @close="closing = null"
    >
      <div v-if="closing" class="grid gap-3 text-sm">
        <p>{{ t('versions.confirmBody') }}</p>
        <p v-for="sprint in closing.activeSprints ?? []" :key="sprint.id">
          {{
            translate('versions.endSprint', {
              code: `${closing.code} ${sprint.code}`,
              tasks: sprint.openTasks,
              bugs: sprint.openBugs,
            })
          }}
        </p>
        <div v-if="unfinished.length > 0" data-testid="version-unfinished">
          <p class="font-medium">{{ t('versions.unfinished') }}</p>
          <p v-for="req in unfinished" :key="req.code">
            {{ req.code }} {{ req.name }}（{{ t(`phase.${req.phase}`) }}
            {{ req.status ? t(`status.${req.status}`) : '' }}）
            <RouterLink :to="`/projects/${code}/requirements/${req.code}`">{{
              t('versions.markSkipped')
            }}</RouterLink>
          </p>
          <template v-if="moveChoices.length > 0">
            <Label for="version-move-target">{{ t('versions.moveTo') }}</Label>
            <Select id="version-move-target" v-model="moveTarget" data-testid="version-move-target">
              <option value="">{{ t('states.notSet') }}</option>
              <option v-for="item in moveChoices" :key="item.id" :value="item.code">
                {{ item.code }}
              </option>
            </Select>
            <Label for="version-move-reason">{{ t('versions.reason') }}</Label>
            <Textarea
              id="version-move-reason"
              v-model="moveReason"
              rows="2"
              data-testid="version-move-reason"
            />
            <Button
              type="button"
              data-testid="version-move"
              :disabled="!moveTarget || !moveReason.trim()"
              @click="moveUnfinished"
              >{{
                moveTarget
                  ? translate('versions.moveAction', { code: moveTarget })
                  : t('versions.moveTo')
              }}</Button
            >
          </template>
          <p v-else data-testid="version-move-none">{{ t('versions.moveNone') }}</p>
        </div>
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </div>
      <template v-if="closing" #footer>
        <Button variant="ghost" type="button" @click="closing = null">{{
          t('actions.cancel')
        }}</Button>
        <Button
          variant="danger"
          type="button"
          data-testid="version-close-confirm"
          :disabled="closeBlocked"
          @click="confirmClose"
          >{{ t('actions.close') }}</Button
        >
      </template>
    </Dialog>
    <Sheet :open="historyCode !== ''" :title="t('versions.history')" @close="historyCode = ''">
      <AsyncState
        :pending="historyPending"
        :error="historyError"
        :empty="false"
        @retry="refetchHistory()"
      >
        <p v-if="(changes?.items.length ?? 0) === 0" class="text-sm text-muted">
          {{ t('versions.historyEmpty') }}
        </p>
        <ul v-else class="space-y-3 text-sm">
          <li v-for="change in changes?.items ?? []" :key="change.id">
            <template v-if="change.kind === 'scope'">
              <p>
                {{
                  change.action === 'remove' ? t('versions.scopeRemove') : t('versions.scopeAdd')
                }}
                {{ (change.requirements ?? []).join(' ') }}
              </p>
              <p>
                {{ scopeFrom(change) }} →
                {{
                  change.toVersion ||
                  t(change.archiveChange ? 'requirements.archive' : 'requirements.pool')
                }}
              </p>
              <p class="whitespace-pre-wrap">{{ change.reason }}</p>
              <p class="text-muted">{{ change.changedBy }}</p>
            </template>
            <template v-else-if="change.kind === 'milestone'">
              <p>
                {{
                  t('versions.milestoneChange', {
                    code: change.milestoneCode,
                    name: change.milestoneName,
                    from: planDay(change.oldPlanned),
                    to: planDay(change.newPlanned),
                  })
                }}
              </p>
              <p class="whitespace-pre-wrap">{{ change.reason }}</p>
              <p class="text-muted">
                {{ change.changedBy }}
                {{ showWhen(change.createdAt, new Date(), t('time.yesterday')) }}
              </p>
            </template>
            <template v-else>
              <p>
                {{ t(`phase.${change.phase}`) }}
                {{ change.oldPlanned || t('states.none') }} →
                {{ change.newPlanned || t('states.none') }}
              </p>
              <p class="whitespace-pre-wrap">{{ change.reason }}</p>
              <p class="text-muted">{{ change.changedBy }}</p>
            </template>
          </li>
        </ul>
      </AsyncState>
    </Sheet>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="!versions?.items.length"
      @retry="refetch()"
    >
      <template #empty>
        <p>
          {{
            projectWritable(projectInfo?.status) ? t('versions.empty') : t('versions.emptyQuiet')
          }}
        </p>
        <Button v-if="manager" @click="openCreate">{{ t('versions.create') }}</Button>
      </template>
      <article
        v-for="item in versions?.items ?? []"
        :key="item.id"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
      >
        <div class="flex items-center justify-between">
          <h2 class="font-medium">{{ item.code }}</h2>
          <span class="text-sm">{{
            item.status === 'closed' ? t('versions.closed') : t('versions.open')
          }}</span>
        </div>
        <p class="whitespace-pre-wrap text-sm">{{ item.scope }}</p>
        <p class="text-sm text-muted">
          {{ t('versions.requirements', { count: item.requirementCount ?? 0 }) }}
          {{ t('versions.released', { count: item.releasedCount ?? 0 }) }}
          {{ t('versions.planChanges', { count: item.planChanges ?? 0 }) }}
        </p>
        <ul class="text-sm text-muted">
          <li v-for="phase in item.phases" :key="phase.phase">
            {{ t(`phase.${phase.phase}`) }} {{ phase.plannedOn || t('states.none') }}
            <template v-if="phase.adjusted">
              {{ t('versions.baseline', { date: phase.baselineOn }) }}
            </template>
          </li>
        </ul>
        <div class="flex flex-wrap gap-2">
          <RouterLink
            class="inline-flex h-8 items-center text-sm text-primary"
            :to="`/projects/${code}/versions/${item.code}/delivery`"
            >{{ t('versions.delivery') }}</RouterLink
          >
          <Button variant="ghost" data-testid="plan-history" @click="historyCode = item.code">{{
            t('versions.history')
          }}</Button>
          <Button v-if="canEdit(item)" variant="ghost" @click="edit(item)">{{
            t('versions.edit')
          }}</Button>
          <Button
            v-if="item.allowedActions?.includes('close')"
            variant="danger"
            data-testid="version-close"
            @click="askClose(item)"
            >{{ t('actions.close') }}</Button
          >
          <Button
            v-if="item.allowedActions?.includes('reopen')"
            variant="ghost"
            data-testid="version-reopen"
            @click="setStatus(item, 'open')"
            >{{ t('actions.reopen') }}</Button
          >
        </div>
      </article>
    </AsyncState>
  </ListPage>
</template>
