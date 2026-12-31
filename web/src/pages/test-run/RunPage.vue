<script setup lang="ts">
import RetestBadges from '@/components/RetestBadges.vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import type { components } from '@/api/schema'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AttachmentField from '@/components/attachments/AttachmentField.vue'
import { allowFileDrop, useAttachmentQueue } from '@/components/attachments/queue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { confirm } from '@/lib/confirm'
import { projectWritable } from '@/lib/phases'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const results = ['pass', 'fail', 'blocked', 'skipped'] as const
const severities = ['1', '2', '3', '4'] as const
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const code = computed(() => String(route.params.run ?? ''))
const error = ref<unknown>(null)
const showAdd = ref(false)
const showEdit = ref(false)
const draft = ref('')
const actual = ref('')
const fileBug = ref(false)
const showBug = ref(false)
const bugSeverity = ref('')
const pickedSeverity = ref('')
const resultFiles = useAttachmentQueue()
const bugFiles = useAttachmentQueue()
const pendingBug = ref('')
const saving = ref(false)
const uploading = ref(false)
const bugTarget = ref<'result' | 'saved'>('saved')
const addForm = reactive({ requirement: '', cases: '' })
const editForm = reactive({ name: '', ownerId: '', startsOn: '', endsOn: '' })

const {
  data: run,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'test-runs', code.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/test-runs/{run}', {
        params: { path: { project: project.value, run: code.value } },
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
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)
const resultFilter = computed(() => {
  const value = typeof route.query.result === 'string' ? route.query.result : ''
  return value
})
const visible = computed(() =>
  (run.value?.cases ?? []).filter((item) =>
    resultFilter.value === 'retest'
      ? !!(item.retest?.change || item.retest?.regression?.length)
      : !resultFilter.value || item.result === resultFilter.value,
  ),
)
const current = computed(() => {
  const picked = typeof route.query.case === 'string' ? route.query.case : ''
  const shown = visible.value.find((item) => item.case === picked)
  if (shown) return shown
  if (picked && resultFilter.value !== 'retest') {
    const any = (run.value?.cases ?? []).find((item) => item.case === picked)
    if (any) return any
  }
  return visible.value[0]
})
const allDone = computed(() => {
  const cases = run.value?.cases ?? []
  return cases.length > 0 && cases.every((item) => item.result !== 'pending')
})
function nextUnrun(fromCase: string) {
  const list = visible.value
  const index = list.findIndex((item) => item.case === fromCase)
  const pending = (start: number, end: number) => {
    for (let i = start; i < end; i += 1) {
      const item = list[i]
      if (item && item.result === 'pending' && item.case !== fromCase) return item.case
    }
    return ''
  }
  if (index >= 0) return pending(index + 1, list.length) || pending(0, index)
  return pending(0, list.length)
}
const saveLabel = computed(() =>
  nextUnrun(current.value?.case ?? '') ? t('test-run.saveNext') : t('actions.save'),
)
const saveDisabled = computed(() => {
  if (!draft.value || saving.value || pendingBug.value) return true
  if (draft.value === 'fail' && actual.value.trim() === '') return true
  if (draft.value === 'fail' && fileBug.value && pickedSeverity.value === '') return true
  return false
})
const actualRequiredError = computed(() => {
  const err = error.value
  return err instanceof ApiError && err.code === 'REASON_REQUIRED'
})
const can = (action: string) => run.value?.allowedActions.includes(action) ?? false

function resetForm() {
  draft.value = ''
  actual.value = ''
  fileBug.value = false
  pickedSeverity.value = ''
  resultFiles.clear()
  bugSeverity.value = ''
  showBug.value = false
}

watch(
  () => current.value?.case,
  () => {
    resetForm()
  },
)

watch([draft, actual, fileBug], () => {
  error.value = null
})

function resultLabel(value: string) {
  if (
    value === 'pass' ||
    value === 'fail' ||
    value === 'blocked' ||
    value === 'skipped' ||
    value === 'pending'
  ) {
    return t(`test-run.resultValue.${value}`)
  }
  return value
}

function rateText(row: {
  passed: number
  failed: number
  passRate: number
  skipped: number
  pending: number
}) {
  const rate = row.passed + row.failed === 0 ? t('test-run.noRate') : `${row.passRate}%`
  return String(t('test-run.rateDetail', { rate, skipped: row.skipped, pending: row.pending }))
}

function openBug(target: 'result' | 'saved') {
  if (saving.value || pendingBug.value) return
  error.value = null
  bugTarget.value = target
  bugSeverity.value = target === 'result' ? pickedSeverity.value : ''
  bugFiles.clear()
  if (target === 'result') bugFiles.files = [...resultFiles.files]
  showBug.value = true
}

function toggleFileBug(event: Event) {
  const input = event.target
  if (!(input instanceof HTMLInputElement)) return
  if (!input.checked) {
    fileBug.value = false
    pickedSeverity.value = ''
    resultFiles.clear()
    return
  }
  input.checked = false
  openBug('result')
}

function closeBug() {
  if (saving.value) return
  showBug.value = false
  bugFiles.clear()
}

// The run response identifies the new bug by code; uploads need its id. Keep
// this target separate from the current case, which may already have advanced.
async function uploadEvidence() {
  if (uploading.value || !pendingBug.value) return
  uploading.value = true
  bugFiles.error = null
  try {
    const bug = await call(
      api.GET('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project: project.value, bug: pendingBug.value } },
      }),
    )
    if (await bugFiles.upload(project.value, 'bug', bug.id)) pendingBug.value = ''
  } catch (err) {
    bugFiles.error = err
  } finally {
    uploading.value = false
  }
}

function attachEvidence(updated: components['schemas']['TestRun'], caseCode: string) {
  if (!bugFiles.files.length) return
  const bug = updated.cases.find((item) => item.case === caseCode)?.bug
  if (!bug) return
  pendingBug.value = bug
  void uploadEvidence()
}

async function closeEvidence() {
  if (uploading.value || !pendingBug.value) return
  const ok = await confirm({
    title: t('attachments.skipTitle'),
    body: t('attachments.skipBody', { code: pendingBug.value }),
    action: t('attachments.skip'),
    danger: true,
  })
  if (!ok) return
  bugFiles.clear()
  pendingBug.value = ''
}

function pick(caseCode: string) {
  void router.replace({ query: { ...route.query, case: caseCode } })
}

function setResult(value: string) {
  const next = { ...route.query }
  if (value) next.result = value
  else delete next.result
  void router.replace({ query: next })
}

async function saveResult() {
  if (!current.value || saveDisabled.value || showBug.value) return
  const filing = draft.value === 'fail' && fileBug.value
  saving.value = true
  error.value = null
  const caseCode = current.value.case
  const evidence = filing ? [...resultFiles.files] : []
  try {
    const updated = await call(
      api.POST('/api/projects/{project}/test-runs/{run}/results', {
        params: { path: { project: project.value, run: code.value } },
        body: {
          items: [
            {
              case: caseCode,
              result: draft.value,
              actual: actual.value || undefined,
              fileBug: filing,
              severity: filing ? Number(pickedSeverity.value) : undefined,
            },
          ],
        },
      }),
    )
    if (evidence.length) {
      bugFiles.files = evidence
      attachEvidence(updated, caseCode)
    }
    const next = nextUnrun(caseCode)
    succeeded(String(t('actions.saved')))
    await invalidateProject(project.value)
    if (next) pick(next)
    else resetForm()
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function confirmBug() {
  if (bugSeverity.value === '' || saving.value) return
  if (bugTarget.value === 'result') {
    fileBug.value = true
    pickedSeverity.value = bugSeverity.value
    resultFiles.files = [...bugFiles.files]
    closeBug()
    return
  }
  await fileSavedBug()
}

async function fileSavedBug() {
  if (!current.value || bugSeverity.value === '') return
  const caseCode = current.value.case
  saving.value = true
  error.value = null
  try {
    const updated = await call(
      api.POST('/api/projects/{project}/test-runs/{run}/cases/{case}/bug', {
        params: { path: { project: project.value, run: code.value, case: caseCode } },
        body: { severity: Number(bugSeverity.value) },
      }),
    )
    showBug.value = false
    attachEvidence(updated, caseCode)
    succeeded(String(t('test-run.filed')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function complete() {
  const ok = await confirm({
    title: String(t('test-run.confirmTitle', { name: run.value?.name || code.value })),
    body: String(t('test-run.confirmBody')),
    action: String(t('test-run.complete')),
  })
  if (!ok) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/test-runs/{run}/complete', {
        params: { path: { project: project.value, run: code.value } },
      }),
    )
    succeeded(String(t('test-run.marked')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

async function addCases() {
  error.value = null
  const cases = addForm.cases
    .split(/[\s,]+/)
    .map((item) => item.trim())
    .filter(Boolean)
  if (cases.length === 0 && !addForm.requirement) return
  try {
    await call(
      api.POST('/api/projects/{project}/test-runs/{run}/cases', {
        params: { path: { project: project.value, run: code.value } },
        body: { cases, requirement: addForm.requirement || undefined },
      }),
    )
    showAdd.value = false
    addForm.cases = ''
    addForm.requirement = ''
    succeeded(String(t('test-run.addedCases')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function openEdit() {
  if (!run.value) return
  error.value = null
  editForm.name = run.value.name
  editForm.ownerId = run.value.ownerId
  editForm.startsOn = run.value.startsOn ?? ''
  editForm.endsOn = run.value.endsOn ?? ''
  showEdit.value = true
}

async function saveRun() {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/test-runs/{run}', {
        params: { path: { project: project.value, run: code.value } },
        body: {
          name: editForm.name,
          ownerId: editForm.ownerId || undefined,
          startsOn: editForm.startsOn || undefined,
          endsOn: editForm.endsOn || undefined,
        },
      }),
    )
    showEdit.value = false
    succeeded(String(t('actions.saved')))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="`/projects/${project}/test-runs`"
    :missing-label="t('test-run.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="run"
      :crumbs="[
        { label: t('nav.runs'), to: `/projects/${project}/test-runs` },
        { label: run.code },
      ]"
    >
      <template #title>
        <h1 class="text-xl font-semibold">{{ run.code }} {{ run.name }}</h1>
        <p class="mt-1 text-sm text-muted">
          {{ run.version }} ·
          <span class="status status-compact" :data-status="run.status">
            <StatusIcon :status="run.status" />
            {{ t(`test-run.statusValue.${run.status}`) }}
          </span>
          ·
          {{ t('test-run.progress') }} {{ run.executed }}/{{ run.total }} ·
          {{ t('test-run.passRate') }} {{ rateText(run) }}
        </p>
      </template>
      <template #actions>
        <Button v-if="can('edit')" variant="ghost" @click="openEdit">{{
          t('test-run.edit')
        }}</Button>
        <Button v-if="can('add')" variant="ghost" @click="showAdd = true">{{
          t('test-run.add')
        }}</Button>
        <Button v-if="can('complete')" @click="complete">{{ t('test-run.complete') }}</Button>
      </template>
      <Alert v-if="error && !actualRequiredError && !showAdd && !showEdit && !showBug">{{
        plainError(translate, error)
      }}</Alert>
      <EmptyState v-if="run.cases.length === 0">
        <p>
          {{
            projectWritable(projectInfo?.status) ? t('test-run.empty') : t('test-run.emptyQuiet')
          }}
        </p>
        <Button v-if="can('add') && projectWritable(projectInfo?.status)" @click="showAdd = true">{{
          t('test-run.add')
        }}</Button>
      </EmptyState>
      <div v-else class="grid gap-4 lg:grid-cols-[16rem_1fr]">
        <div>
          <Label for="filter-result">{{ t('test-run.filter') }}</Label>
          <Select
            id="filter-result"
            :model-value="resultFilter"
            data-testid="filter-result"
            @update:model-value="setResult"
          >
            <option value="">{{ t('test-run.allResult') }}</option>
            <option value="retest">{{ t('cases.actionable') }}</option>
            <option value="pending">{{ t('test-run.resultValue.pending') }}</option>
            <option v-for="item in results" :key="item" :value="item">
              {{ t(`test-run.resultValue.${item}`) }}
            </option>
          </Select>
          <ul class="mt-3 space-y-1 text-sm" data-testid="run-cases">
            <li v-for="item in visible" :key="item.case">
              <button
                type="button"
                class="flex w-full items-center justify-between rounded-md px-2 py-1 text-left"
                :class="item.case === current?.case ? 'case-current' : ''"
                :aria-current="item.case === current?.case ? 'true' : undefined"
                @click="pick(item.case)"
              >
                <span
                  >{{ item.case }} {{ item.title }}
                  <span v-if="item.retest?.change" class="pill" data-tone="blocked">{{
                    t('cases.change')
                  }}</span>
                  <span v-if="item.retest?.regression?.length" class="pill" data-tone="blocked">{{
                    t('cases.regression')
                  }}</span>
                  <span v-if="item.retest?.waiting?.length" class="pill" data-tone="fail">{{
                    t('cases.waiting')
                  }}</span>
                  <span
                    v-if="(item.result === 'skipped' || item.result === 'blocked') && item.actual"
                    class="text-muted"
                    >{{ item.actual }}</span
                  ></span
                >
                <span class="pill whitespace-nowrap" :data-tone="item.result">{{
                  resultLabel(item.result)
                }}</span>
              </button>
            </li>
          </ul>
        </div>
        <section v-if="current" class="space-y-4" data-testid="run-current">
          <h2 class="text-base font-semibold">{{ current.case }} {{ current.title }}</h2>
          <RetestBadges :project="project" :retest="current.retest" />
          <p v-if="current.requirement" class="text-sm">
            <RouterLink
              class="underline"
              :to="`/projects/${project}/requirements/${current.requirement}`"
              >{{ current.requirement }}</RouterLink
            >
          </p>
          <p v-if="current.precondition" class="whitespace-pre-wrap text-sm">
            {{ t('test-run.precondition') }}：{{ current.precondition }}
          </p>
          <table class="w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('test-run.index') }}</th>
                <th class="p-2">{{ t('test-run.action') }}</th>
                <th class="p-2">{{ t('test-run.expected') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(step, index) in current.steps" :key="index" class="border-b">
                <td class="p-2">{{ index + 1 }}</td>
                <td class="p-2 whitespace-pre-wrap">{{ step.action }}</td>
                <td class="p-2 whitespace-pre-wrap">{{ step.expected }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="current.bug && !current.executedAt">
            <RouterLink class="underline" :to="`/projects/${project}/bugs/${current.bug}`">{{
              current.bug
            }}</RouterLink>
          </p>
          <div v-if="current.executedAt" class="space-y-1 text-sm" data-testid="last-result">
            <p>{{ t('test-run.result') }}：{{ resultLabel(current.result) }}</p>
            <p class="whitespace-pre-wrap">
              {{ t('test-run.actual') }}：{{ current.actual || '—' }}
            </p>
            <p>
              <ActorName
                v-if="current.executorName"
                :name="current.executorName"
                :kind="current.executorKind"
                :owner="current.executorOwner"
              />
              {{ showWhen(current.executedAt, new Date(), t('time.yesterday')) }}
            </p>
            <p v-if="current.bug">
              <RouterLink class="underline" :to="`/projects/${project}/bugs/${current.bug}`">{{
                current.bug
              }}</RouterLink>
            </p>
          </div>
          <form
            v-if="current.allowedActions.includes('record')"
            class="grid gap-3"
            @submit.prevent="saveResult"
            @paste="draft === 'fail' && fileBug && !saving && resultFiles.take($event)"
          >
            <h3 v-if="current.executedAt" class="text-sm font-medium">{{ t('test-run.again') }}</h3>
            <fieldset>
              <legend class="text-sm font-medium">{{ t('test-run.result') }}</legend>
              <div class="mt-2 flex flex-wrap gap-4">
                <label v-for="item in results" :key="item" class="text-sm">
                  <input v-model="draft" type="radio" name="result" :value="item" />
                  {{ t(`test-run.resultValue.${item}`) }}
                </label>
              </div>
            </fieldset>
            <Label for="actual">
              {{ t('test-run.actual') }}
              <span v-if="draft === 'fail'" class="field-required">{{
                t('test-run.required')
              }}</span>
            </Label>
            <Textarea id="actual" v-model="actual" data-testid="actual" />
            <p v-if="draft === 'fail'" class="text-sm" data-testid="fail-actual">
              {{ t('test-run.failNeedsActual') }}
            </p>
            <label v-if="draft === 'fail' && !current.bug" class="text-sm">
              <input
                type="checkbox"
                data-testid="file-bug"
                :checked="fileBug"
                @change="toggleFileBug"
              />
              {{ t('test-run.fileBug') }}
              <template v-if="fileBug">
                {{
                  t('test-run.pickedSeverity', {
                    level: pickedSeverity,
                    name: t(`test-run.severityLevel.${pickedSeverity}`),
                  })
                }}
                <button type="button" class="underline" @click.prevent="openBug('result')">
                  {{ t('test-run.changeSeverity') }}
                </button>
              </template>
            </label>
            <AttachmentField
              v-if="draft === 'fail' && fileBug"
              :queue="resultFiles"
              :disabled="saving"
            />
            <div v-if="allDone" class="flex flex-wrap items-center gap-3">
              <span data-testid="run-done">{{ t('test-run.allDone') }}</span>
              <Button v-if="can('complete')" type="button" variant="ghost" @click="complete">{{
                t('test-run.complete')
              }}</Button>
            </div>
            <Button
              v-if="!allDone || draft"
              type="submit"
              data-testid="save-result"
              :disabled="saveDisabled"
              :pending="saving && !showBug"
              >{{ saveLabel }}</Button
            >
          </form>
          <Button
            v-if="current.allowedActions.includes('file_bug')"
            data-testid="file-saved"
            @click="openBug('saved')"
          >
            {{ t('test-run.fileBug') }}
          </Button>
        </section>
        <EmptyState v-else>
          <p>{{ t('cases.noMatch') }}</p>
          <Button variant="ghost" @click="setResult('')">{{ t('test-run.allResult') }}</Button>
        </EmptyState>
      </div>
    </DetailPage>
  </AsyncState>

  <Dialog :open="showBug" :title="t('test-run.fileBug')" @close="closeBug">
    <form
      id="file-bug"
      class="grid gap-4"
      @submit.prevent="confirmBug"
      @paste="!saving && bugFiles.take($event)"
      @dragover="allowFileDrop"
      @drop="!saving && bugFiles.take($event)"
    >
      <fieldset data-testid="bug-severity" :disabled="saving">
        <legend class="text-sm font-medium">{{ t('test-run.severity') }}</legend>
        <div class="mt-2 grid gap-2">
          <label v-for="level in severities" :key="level" class="text-sm">
            <input v-model="bugSeverity" type="radio" name="severity" :value="level" />
            {{ level }} {{ t(`test-run.severityLevel.${level}`) }}
            <span
              v-if="level === '1' || level === '2'"
              class="ml-2 text-xs text-muted"
              data-testid="blocks-gate"
              >{{ t('test-run.blocksGate') }}</span
            >
          </label>
        </div>
      </fieldset>
      <AttachmentField :queue="bugFiles" :disabled="saving" />
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" :disabled="saving" @click="closeBug">{{
        t('actions.cancel')
      }}</Button>
      <Button
        type="submit"
        form="file-bug"
        data-testid="confirm-bug"
        :pending="saving"
        :disabled="bugSeverity === ''"
        >{{ t('test-run.fileBug') }}</Button
      >
    </template>
  </Dialog>

  <Dialog :open="!!pendingBug" :title="t('attachments.title')" @close="closeEvidence">
    <p class="mb-3 text-sm" role="status">
      {{
        uploading
          ? pendingBug
          : t('attachments.pending', { code: pendingBug, count: bugFiles.files.length })
      }}
    </p>
    <AttachmentField
      :queue="bugFiles"
      locked
      :disabled="uploading"
      @removed="!bugFiles.files.length && (pendingBug = '')"
    />
    <template #footer>
      <Button variant="ghost" :disabled="uploading" @click="closeEvidence">{{
        t('actions.close')
      }}</Button>
      <Button data-testid="retry-files" :pending="uploading" @click="uploadEvidence">{{
        t('attachments.retry')
      }}</Button>
    </template>
  </Dialog>

  <Sheet :open="showAdd" :title="t('test-run.add')" @close="showAdd = false">
    <form id="add-cases" class="grid gap-4" @submit.prevent="addCases">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="add-requirement">{{ t('test-run.requirement') }}</Label>
      <Select id="add-requirement" v-model="addForm.requirement" data-testid="add-requirement">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in requirements?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }} {{ item.name }}
        </option>
      </Select>
      <Label for="add-cases">{{ t('test-run.cases') }}</Label>
      <Textarea
        id="add-cases"
        v-model="addForm.cases"
        data-testid="add-cases"
        :placeholder="t('test-run.casesHint')"
      />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showAdd = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="add-cases">{{ t('test-run.add') }}</Button>
    </template>
  </Sheet>

  <Sheet :open="showEdit" :title="t('test-run.edit')" @close="showEdit = false">
    <form id="edit-run" class="grid gap-4" @submit.prevent="saveRun">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="run-name">{{ t('test-run.name') }}</Label>
      <Input id="run-name" v-model="editForm.name" required data-testid="run-name" />
      <Label for="run-owner">{{ t('test-run.owner') }}</Label>
      <Select id="run-owner" v-model="editForm.ownerId">
        <option value="">{{ t('test-run.me') }}</option>
        <option v-for="person in people" :key="person.userId" :value="person.userId">
          {{ person.name }}
        </option>
      </Select>
      <Label for="run-start">{{ t('test-run.startsOn') }}</Label>
      <Input id="run-start" v-model="editForm.startsOn" type="date" />
      <Label for="run-end">{{ t('test-run.endsOn') }}</Label>
      <Input id="run-end" v-model="editForm.endsOn" type="date" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showEdit = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-run">{{ t('actions.save') }}</Button>
    </template>
  </Sheet>
</template>
