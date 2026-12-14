<script setup lang="ts">
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useListReturn } from '@/lib/work-list'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import ArtifactLink from '@/components/ArtifactLink.vue'
import CommentBox from '@/components/CommentBox.vue'
import RequestReviewDialog from '@/components/RequestReviewDialog.vue'
import RequirementBody from '@/components/RequirementBody.vue'
import { savedImages } from '@/components/attachments/bodyImages'
import { useAttachmentQueue } from '@/components/attachments/queue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import ReasonDialog from '@/components/ReasonDialog.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import DropdownMenu from '@/components/ui/dropdown-menu.vue'
import Sheet from '@/components/ui/sheet.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { acceptanceLines as splitAcceptance } from '@/lib/acceptance'
import { showDate } from '@/lib/date'
import { canManageProject, plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { safeHref } from '@/lib/href'
import BugIntake from '@/pages/bugs/BugIntake.vue'
import { canReportBug, canWork, projectWritable } from '@/lib/phases'

const RequirementEditor = defineAsyncComponent(() => import('@/components/RequirementEditor.vue'))
const images = useAttachmentQueue()
const client = useQueryClient()
const saving = ref(false)
const route = useRoute()
const phasePlay = ref(new Set<string>())
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const listReturn = useListReturn('requirements')
const project = computed(() => String(route.params.project))
const req = computed(() => String(route.params.req))
const error = ref<unknown>(null)
const name = ref('')
const priority = ref('medium')
const docPath = ref('')
const ownerId = ref('')
const bodyText = ref('')
const acceptance = ref('')
const points = ref('')
const source = ref('')
const raisedBy = ref('')
const confirmedBy = ref('')
const confirmVia = ref('')
const confirmedAt = ref('')
const moveOpen = ref(false)
const editing = ref(false)
const reporting = ref(false)
const blockerOpen = ref(false)
const reviewOpen = ref(false)
const copied = ref(false)
const tab = ref('summary')
const moveTarget = ref('')
const moveReason = ref('')
const childName = ref('')
const childRelation = ref('supplement')
const childDocs = ref<string[]>([])
const childNone = ref(false)
const childPlace = ref('')
const childReason = ref('')
const docKinds = ['requirements', 'prototype', 'design', 'test_plan'] as const
const comment = ref('')

const summary = ref('')
const waiting = ref('')
const taskName = reactive<Record<string, string>>({})
const taskDraftOpen = reactive<Record<string, boolean>>({})
const doneWhen = reactive<Record<string, string>>({})
const evidence = reactive<Record<string, string>>({})
const reasonOpen = ref(false)
const reason = ref('')
const reasonError = ref('')
const draftBase = ref<{
  code: string
  name: string
  priority: string
  docPath: string
  ownerId: string
  body: string
  acceptance: string
  points: string
  source: string
  raisedBy: string
  confirmedBy: string
  confirmVia: string
  confirmedAt: string
} | null>(null)
const pendingAction = ref<null | {
  kind: 'skip' | 'force' | 'cancel'
  phase?: string
  taskId?: string
  rowVersion?: number
}>(null)

const {
  data: detail,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirement', req.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: req.value } },
      }),
    ),
})

watch(detail, (next, prev) => {
  if (!next || !prev || next.code !== prev.code) {
    phasePlay.value = new Set()
    return
  }
  const play = new Set<string>()
  for (const phase of next.phases) {
    const before = prev.phases.find((item) => item.phase === phase.phase)
    if (before && before.status !== 'passed' && phase.status === 'passed') play.add(phase.phase)
  }
  phasePlay.value = play
})

watch(
  detail,
  (row) => {
    if (!row) return
    const base = draftBase.value
    const dirty =
      base !== null &&
      base.code === row.code &&
      (name.value !== base.name ||
        priority.value !== base.priority ||
        docPath.value !== base.docPath ||
        ownerId.value !== base.ownerId ||
        bodyText.value !== base.body ||
        acceptance.value !== base.acceptance ||
        points.value !== base.points ||
        source.value !== base.source ||
        raisedBy.value !== base.raisedBy ||
        confirmedBy.value !== base.confirmedBy ||
        confirmVia.value !== base.confirmVia ||
        confirmedAt.value !== base.confirmedAt)
    if (dirty) return
    name.value = row.name
    priority.value = row.priority
    docPath.value = row.docPath
    ownerId.value = row.ownerId ?? ''
    bodyText.value = row.body
    acceptance.value = row.acceptance
    points.value = row.storyPoints == null ? '' : String(row.storyPoints)
    source.value = row.source
    raisedBy.value = row.raisedBy
    confirmedBy.value = row.confirmedBy
    confirmVia.value = row.confirmVia
    confirmedAt.value = row.confirmedAt ? row.confirmedAt.slice(0, 10) : ''
    draftBase.value = {
      code: row.code,
      name: name.value,
      priority: priority.value,
      docPath: docPath.value,
      ownerId: ownerId.value,
      body: bodyText.value,
      acceptance: acceptance.value,
      points: points.value,
      source: source.value,
      raisedBy: raisedBy.value,
      confirmedBy: confirmedBy.value,
      confirmVia: confirmVia.value,
      confirmedAt: confirmedAt.value,
    }
  },
  { immediate: true },
)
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
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const { data: tasks } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'tasks', { requirement: req.value }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks', {
        params: {
          path: { project: project.value },
          query: { requirement: req.value, limit: '200' },
        },
      }),
    ),
})
const { data: reviews } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'reviews', { requirement: req.value }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: { path: { project: project.value }, query: { requirement: req.value } },
      }),
    ),
})
const commentQuery = useInfiniteQuery({
  queryKey: computed(() => ['projects', project.value, 'comments', req.value]),
  initialPageParam: 0,
  queryFn: ({ pageParam }) =>
    call(
      api.GET('/api/projects/{project}/comments', {
        params: {
          path: { project: project.value },
          query: {
            target: `requirement:${req.value}`,
            limit: '50',
            offset: String(pageParam),
          },
        },
      }),
    ),
  getNextPageParam: (last, pages, lastPageParam) => {
    if (last.items.length === 0) return undefined
    const loaded = pages.reduce((sum, page) => sum + page.items.length, 0)
    return loaded >= last.total ? undefined : Number(lastPageParam) + 50
  },
})
const comments = computed(() => {
  const pages = commentQuery.data.value?.pages ?? []
  return {
    items: pages.flatMap((page) => page.items),
    total: pages.at(-1)?.total ?? 0,
  }
})

const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const docHref = computed(() => safeHref(docPath.value))
function tasksFor(phase: string) {
  return (tasks.value?.items ?? []).filter((item) => item.phase === phase)
}

const links = computed(() =>
  (reviews.value?.items ?? []).flatMap((review) =>
    review.items
      .filter((item) => item.requirement === req.value)
      .flatMap((item) => item.links.map((link) => ({ review: review.id, link }))),
  ),
)
const worker = computed(
  () => projectWritable(projectInfo.value?.status) && canWork(projectInfo.value?.myRole),
)
const canReport = computed(
  () => projectWritable(projectInfo.value?.status) && canReportBug(projectInfo.value?.myRole),
)
const canManage = computed(() => canManageProject(projectInfo.value))
const childPassed = computed(() => {
  if (childPlace.value === '' || childPlace.value === 'pool') return false
  return (versions.value?.items ?? []).some(
    (item) => item.code === childPlace.value && item.requirementPassed,
  )
})
const childReady = computed(
  () =>
    childName.value.trim() !== '' &&
    (childNone.value || childDocs.value.length > 0) &&
    childPlace.value !== '' &&
    (!childPassed.value || childReason.value.trim() !== ''),
)
const moveNeedsReason = computed(() => {
  const codes = [detail.value?.version ?? '', moveTarget.value]
  return codes.some(
    (code) =>
      code !== '' &&
      (versions.value?.items ?? []).some((item) => item.code === code && item.requirementPassed),
  )
})
const { data: files } = useQuery({
  queryKey: computed(() => ['attachments', project.value, 'requirement', detail.value?.id ?? '']),
  enabled: computed(() => Boolean(detail.value?.id)),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/attachments', {
        params: {
          path: { project: project.value },
          query: { objectType: 'requirement', objectId: detail.value?.id ?? '' },
        },
      }),
    ),
})
const imageUrls = computed(() => savedImages(project.value, files.value?.items))
watch(
  () => detail.value?.id,
  () => images.clear(),
)
const currentPhaseRow = computed(() => {
  const rows = detail.value?.phases ?? []
  return (
    rows.find((row) => row.phase === detail.value?.currentPhase) ??
    rows.find((row) => row.status !== 'passed' && row.status !== 'skipped') ??
    rows[0]
  )
})
const phaseTasks = computed(() =>
  (tasks.value?.items ?? []).filter((item) => item.phase === currentPhaseRow.value?.phase),
)
const phaseReady = computed(() =>
  phaseTasks.value.every(
    (item) =>
      item.status === 'pending_review' || item.status === 'passed' || item.status === 'cancelled',
  ),
)
const primary = computed(() => {
  const phase = currentPhaseRow.value
  if (!phase || !worker.value) return ''
  if (phase.status === 'not_started' && phase.allowedActions.includes('start')) return 'start'
  if (phase.status === 'in_progress' && phaseReady.value) return 'review'
  if (phase.allowedActions.includes('create_task')) return 'task'
  return ''
})
const revisionIndex = ref(0)
const comparison = computed(() => {
  const row = detail.value
  if (!row?.revisions.length) return
  const index = Math.max(0, row.revisions.length - 1 - revisionIndex.value)
  const before = row.revisions[index]!
  const after = row.revisions[index + 1] ?? row
  return [
    { label: t('requirement.body'), before: before.body, after: after.body },
    { label: t('requirement.acceptance'), before: before.acceptance, after: after.acceptance },
  ].filter((field) => field.before !== field.after)
})
const tabs = computed(() => [
  { id: 'summary', label: t('requirement.overview') },
  { id: 'tasks', label: `${t('requirement.tasks')} ${tasks.value?.total ?? 0}` },
  { id: 'reviews', label: `${t('requirement.reviews')} ${reviews.value?.total ?? 0}` },
  { id: 'files', label: `${t('requirement.files')} ${files.value?.total ?? 0}` },
  { id: 'discussion', label: `${t('requirement.comments')} ${comments.value?.total ?? 0}` },
  { id: 'history', label: `${t('requirement.history')} ${detail.value?.revisions.length ?? 0}` },
])
const openVersions = computed(() =>
  (versions.value?.items ?? []).filter((item) => item.status !== 'closed'),
)
const acceptanceLines = computed(() => splitAcceptance(acceptance.value))
const requestRows = computed(() => {
  const row = detail.value
  if (!row) return []
  const phase = currentPhaseRow.value?.phase ?? ''
  const missing =
    (phase === 'requirement' || phase === 'testing') &&
    splitAcceptance(row.acceptance ?? '').length === 0
  return [{ code: row.code, name: row.name, ...(missing ? { noAcceptance: true } : {}) }]
})

async function refresh() {
  await invalidateProject(project.value)
}

async function save() {
  if (saving.value || !detail.value) return
  saving.value = true
  error.value = null
  try {
    const row = detail.value
    if (!row.bodyLocked && images.images.size) {
      images.prepareImages(bodyText.value)
      const ok = await images.upload(project.value, 'requirement', row.id)
      await client.invalidateQueries({
        queryKey: ['attachments', project.value, 'requirement', row.id],
      })
      if (!ok) throw images.error
    }
    await call(
      api.PATCH('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: req.value } },
        body: {
          name: name.value,
          priority: priority.value,
          docPath: docPath.value,
          ownerId: ownerId.value,
          body: detail.value?.bodyLocked ? undefined : bodyText.value,
          acceptance: detail.value?.bodyLocked ? undefined : acceptance.value,
          source: source.value,
          raisedBy: raisedBy.value,
          confirmedBy: confirmedBy.value,
          confirmVia: confirmVia.value,
          confirmedAt: confirmedAt.value || undefined,
          clearConfirmed: confirmedAt.value === '',
          storyPoints: points.value === '' ? undefined : Number(points.value),
          clearPoints: points.value === '',
        },
      }),
    )
    images.clear()
    draftBase.value = null
    editing.value = false
    succeeded(translate('actions.saved'))
    await refresh()
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function asked() {
  reviewOpen.value = false
  succeeded(translate('requirement.asked'))
  await refresh()
}

async function copyLink() {
  await navigator.clipboard?.writeText(window.location.href)
  copied.value = true
}

async function start(phase: string, rowVersion: number) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/start', {
        params: { path: { project: project.value, req: req.value, phase } },
        body: { rowVersion },
      }),
    )
    succeeded(translate('requirement.started'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function ask(
  kind: 'skip' | 'force' | 'cancel',
  extra: { phase?: string; taskId?: string; rowVersion?: number },
) {
  pendingAction.value = { kind, ...extra }
  reason.value = ''
  reasonError.value = ''
  reasonOpen.value = true
}

async function confirmReason() {
  const action = pendingAction.value
  if (!action) return
  reasonError.value = ''
  try {
    if (action.kind === 'cancel' && action.taskId) {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/cancel', {
          params: { path: { project: project.value, taskId: action.taskId } },
          body: { rowVersion: action.rowVersion ?? 0, reason: reason.value },
        }),
      )
    } else if (action.kind === 'skip' && action.phase) {
      await call(
        api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/skip', {
          params: { path: { project: project.value, req: req.value, phase: action.phase } },
          body: { rowVersion: action.rowVersion ?? 0, reason: reason.value },
        }),
      )
    } else if (action.phase) {
      await call(
        api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/start', {
          params: { path: { project: project.value, req: req.value, phase: action.phase } },
          body: { rowVersion: action.rowVersion ?? 0, force: true, reason: reason.value },
        }),
      )
    }
    reasonOpen.value = false
    succeeded(
      translate(
        action.kind === 'cancel'
          ? 'task.cancelled'
          : action.kind === 'skip'
            ? 'requirement.skipped'
            : 'requirement.forced',
      ),
    )
    await refresh()
  } catch (err) {
    reasonError.value = plainError(translate, err)
  }
}

async function createTask(phase: string) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/tasks', {
        params: { path: { project: project.value, req: req.value } },
        body: {
          phase,
          name: taskName[phase] ?? '',
          ...(doneWhen[phase] ? { doneWhen: doneWhen[phase] } : {}),
        },
      }),
    )
    taskName[phase] = ''
    doneWhen[phase] = ''
    succeeded(translate('requirement.taskMade'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function taskAction(id: string, action: 'claim' | 'release' | 'complete') {
  error.value = null
  try {
    if (action === 'claim') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else if (action === 'release') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/release', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/complete', {
          params: { path: { project: project.value, taskId: id } },
          body: { evidence: evidence[id] ?? '' },
        }),
      )
      evidence[id] = ''
    }
    succeeded(
      translate(
        action === 'claim'
          ? 'done.claimed'
          : action === 'release'
            ? 'done.released'
            : 'done.completed',
      ),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function reportBlocker() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/blockers', {
        params: { path: { project: project.value } },
        body: {
          summary: summary.value,
          ...(waiting.value ? { waitingOn: waiting.value } : {}),
          requirements: [req.value],
        },
      }),
    )
    summary.value = ''
    waiting.value = ''
    blockerOpen.value = false
    succeeded(translate('blockers.reported'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function clearBlocker(id: string) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
        params: { path: { project: project.value, blockerId: id } },
      }),
    )
    succeeded(translate('requirement.cleared'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function openMove() {
  moveReason.value = ''
  error.value = null
  moveOpen.value = true
}

async function moveRequirement() {
  if (moveNeedsReason.value && moveReason.value.trim() === '') return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/move', {
        params: { path: { project: project.value, req: req.value } },
        body: {
          ...(moveTarget.value ? { version: moveTarget.value } : {}),
          ...(moveNeedsReason.value ? { reason: moveReason.value.trim() } : {}),
        },
      }),
    )
    moveOpen.value = false
    succeeded(translate('requirement.moved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function toggleChildNone(checked: boolean) {
  childNone.value = checked
  if (checked) childDocs.value = []
}

function toggleChildDoc(kind: string, checked: boolean) {
  if (checked) childNone.value = false
  childDocs.value = checked
    ? [...childDocs.value, kind]
    : childDocs.value.filter((item) => item !== kind)
}

async function addChild() {
  if (!childReady.value) return
  error.value = null
  try {
    const created = await call(
      api.POST('/api/projects/{project}/requirements', {
        params: { path: { project: project.value } },
        body: {
          name: childName.value.trim(),
          priority: 'medium',
          related: req.value,
          relation: childRelation.value,
          affectedDocs: childNone.value ? ['none'] : [...childDocs.value],
          ...(childPlace.value === 'pool' ? { pool: true } : { version: childPlace.value }),
          ...(childPassed.value ? { join: 'change', reason: childReason.value.trim() } : {}),
        },
      }),
    )
    childName.value = ''
    childDocs.value = []
    childNone.value = false
    childPlace.value = ''
    childReason.value = ''
    succeeded(translate('done.registered', { code: created.code }))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function addComment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/comments', {
        params: { path: { project: project.value } },
        body: { target: `requirement:${req.value}`, body: comment.value },
      }),
    )
    comment.value = ''
    succeeded(translate('done.added'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="listReturn"
    :missing-label="t('requirement.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="detail"
      :crumbs="[
        { label: projectInfo?.name || project, to: `/projects/${project}` },
        { label: t('nav.requirements'), to: listReturn },
        { label: detail.code },
      ]"
    >
      <template #title>
        <h1 class="text-xl font-semibold text-ink">{{ detail.code }} {{ detail.name }}</h1>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <span class="status">{{ t(`priority.${detail.priority}`) }}</span>
          <StatusMark
            v-if="currentPhaseRow"
            :status="currentPhaseRow.status"
            :label="t(`phase.${currentPhaseRow.phase}`)"
          />
        </div>
      </template>
      <template #actions>
        <Button
          v-if="primary === 'start' && currentPhaseRow"
          @click="start(currentPhaseRow.phase, currentPhaseRow.rowVersion)"
        >
          {{ t('actions.start') }}
        </Button>
        <Button v-else-if="primary === 'review'" @click="reviewOpen = true">{{
          t('requirement.request')
        }}</Button>
        <Button v-else-if="primary === 'task'" @click="tab = 'tasks'">{{
          t('requirement.createTask')
        }}</Button>
        <Button v-if="worker" variant="ghost" @click="editing = true">{{
          t('requirement.edit')
        }}</Button>
        <RouterLink
          class="self-center text-sm text-primary hover:underline"
          :to="{ name: 'bugs', params: { project }, query: { requirement: req } }"
          >{{ t('requirements.linked') }}</RouterLink
        >
        <Button v-if="canReport" variant="ghost" @click="reporting = true">{{
          t('bugs.create')
        }}</Button>
        <DropdownMenu v-if="worker">
          <template #trigger>
            <Button variant="ghost" :aria-label="t('requirement.more')">⋯</Button>
          </template>
          <button type="button" class="menu-item w-full" @click="openMove">
            {{ t('requirement.move') }}
          </button>
          <button type="button" class="menu-item w-full" @click="blockerOpen = true">
            {{ t('requirement.blocker') }}
          </button>
          <button type="button" class="menu-item w-full" @click="copyLink">
            {{ copied ? t('requirement.copied') : t('requirement.copy') }}
          </button>
        </DropdownMenu>
      </template>
      <template #steps>
        <ol class="steps">
          <li v-for="phase in detail.phases" :key="phase.phase">
            <div class="step" :class="{ 'step-on': phase.phase === currentPhaseRow?.phase }">
              <StatusMark
                :status="phase.status"
                :label="t(`phase.${phase.phase}`)"
                stamp
                :play="phasePlay.has(phase.phase)"
              />
              <p v-if="phase.blockerSummary" class="mt-1 text-xs text-danger">
                {{ phase.blockerSummary }}
              </p>
              <RouterLink
                v-if="phase.reviewId"
                class="mt-1 block text-xs"
                :to="`/projects/${project}/reviews/${phase.reviewId}`"
              >
                {{ t('reviewStatus.pending') }}
              </RouterLink>
            </div>
          </li>
        </ol>
      </template>
      <div class="mb-3 flex gap-4 border-b border-line" role="tablist">
        <button
          v-for="item in tabs"
          :key="item.id"
          type="button"
          role="tab"
          class="border-b-2 px-1 pb-2 text-sm"
          :class="
            tab === item.id
              ? 'border-primary font-medium text-primary'
              : 'border-transparent text-muted'
          "
          @click="tab = item.id"
        >
          {{ item.label }}
        </button>
      </div>
      <div v-show="tab === 'summary'" class="space-y-4">
        <p
          v-if="detail.bodyLocked"
          data-testid="requirement-locked"
          class="mb-4 rounded-md border border-line bg-canvas px-3 py-2 text-sm"
        >
          {{ worker ? t('requirement.locked') : t('requirement.lockedAsk') }}
        </p>
        <section class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">{{ t('requirement.body') }}</h2>
          <RequirementBody v-if="detail.bodyHtml" :html="detail.bodyHtml" :images="imageUrls" />
          <p v-else class="mt-2 text-sm text-muted">{{ t('states.none') }}</p>
          <h2 class="mt-4 text-base font-semibold">{{ t('requirement.acceptance') }}</h2>
          <ul class="req-acceptance mt-2 list-disc pl-5 text-sm">
            <li v-for="line in acceptanceLines" :key="line">{{ line }}</li>
            <li v-if="acceptanceLines.length === 0">{{ t('states.none') }}</li>
          </ul>
        </section>
        <section class="rounded-lg border border-line bg-white p-5">
          <h2 class="text-base font-semibold">{{ t('requirement.children') }}</h2>
          <p v-if="detail.related" class="mt-2 text-sm">
            {{ t(`requirement.${detail.relation || 'supplement'}`) }}
            <RouterLink :to="`/projects/${project}/requirements/${detail.related}`">{{
              detail.related
            }}</RouterLink>
          </p>
          <p
            v-else-if="(detail.children?.length ?? 0) === 0"
            class="mt-2 text-sm text-muted"
            data-testid="children-empty"
          >
            {{ t('requirement.noChildren') }}
          </p>
          <ul v-if="(detail.children?.length ?? 0) > 0" class="mt-2 text-sm">
            <li v-for="child in detail.children" :key="child.code">
              {{ t(`requirement.${child.relation}`) }}
              <RouterLink :to="`/projects/${project}/requirements/${child.code}`"
                >{{ child.code }} {{ child.name }}</RouterLink
              >
            </li>
          </ul>
          <form
            v-if="worker && detail.bodyLocked"
            class="mt-3 grid gap-2"
            @submit.prevent="addChild"
          >
            <Input v-model="childName" name="child-name" :placeholder="t('board.name')" required />
            <Select v-model="childRelation">
              <option value="supplement">{{ t('requirement.supplement') }}</option>
              <option value="change">{{ t('requirement.change') }}</option>
            </Select>
            <fieldset data-testid="affected-docs" class="grid gap-1 text-sm">
              <legend>{{ t('requirement.affected') }}</legend>
              <label v-for="kind in docKinds" :key="kind" class="flex items-center gap-2">
                <input
                  class="accent-primary"
                  type="checkbox"
                  :checked="childDocs.includes(kind)"
                  @change="toggleChildDoc(kind, ($event.target as HTMLInputElement).checked)"
                />
                {{ t(`master-docs.kind.${kind}`) }}
              </label>
              <label class="flex items-center gap-2">
                <input
                  class="accent-primary"
                  type="checkbox"
                  :checked="childNone"
                  @change="toggleChildNone(($event.target as HTMLInputElement).checked)"
                />
                {{ t('requirement.affectedNone') }}
              </label>
              <p class="text-xs text-muted">{{ t('requirement.affectedRequired') }}</p>
            </fieldset>
            <Label for="child-place">{{ t('scope.place') }}</Label>
            <Select id="child-place" v-model="childPlace">
              <option value="">{{ t('scope.choose') }}</option>
              <option value="pool">{{ t('scope.pool') }}</option>
              <option v-for="item in openVersions" :key="item.id" :value="item.code">
                {{ item.code }}
              </option>
            </Select>
            <template v-if="childPassed">
              <Label for="child-reason">{{ t('scope.reason') }}</Label>
              <Textarea id="child-reason" v-model="childReason" rows="2" />
            </template>
            <Button type="submit" :disabled="!childReady">{{
              childRelation === 'change'
                ? t('requirement.addChange')
                : t('requirement.addSupplement')
            }}</Button>
          </form>
        </section>
        <section class="rounded-lg border border-line bg-white p-5" data-testid="requirement-links">
          <h2 class="text-base font-semibold">{{ t('requirement.links') }}</h2>
          <p v-if="links.length === 0" class="mt-2 text-sm text-muted" data-testid="links-empty">
            {{ t('requirement.noLinks') }}
          </p>
          <ul v-else class="mt-2 text-sm">
            <li v-for="item in links" :key="`${item.review}-${item.link}`">
              <ArtifactLink :href="item.link" />
            </li>
          </ul>
        </section>
      </div>
      <div v-show="tab === 'tasks'" class="space-y-4">
        <div
          v-for="phase in detail.phases"
          :key="phase.phase"
          :data-testid="
            tasksFor(phase.phase).length === 0 ? `phase-empty-${phase.phase}` : undefined
          "
        >
          <div
            :class="
              tasksFor(phase.phase).length
                ? 'rounded-lg border border-line bg-white p-4'
                : 'flex flex-wrap items-center gap-2 text-sm'
            "
          >
            <span v-if="tasksFor(phase.phase).length === 0">{{
              t('requirement.noTasks', { phase: t(`phase.${phase.phase}`) })
            }}</span>
            <StatusMark v-else :status="phase.status" :label="t(`phase.${phase.phase}`)" />
            <div :class="tasksFor(phase.phase).length ? 'mt-2 flex flex-wrap gap-2' : 'contents'">
              <Button
                v-if="phase.allowedActions.includes('start')"
                @click="start(phase.phase, phase.rowVersion)"
              >
                {{ t('actions.start') }}
              </Button>
              <Button
                v-if="phase.allowedActions.includes('force_start')"
                variant="ghost"
                @click="ask('force', { phase: phase.phase, rowVersion: phase.rowVersion })"
              >
                {{ t('actions.forceStart') }}
              </Button>
              <Button
                v-if="phase.allowedActions.includes('skip')"
                variant="ghost"
                @click="ask('skip', { phase: phase.phase, rowVersion: phase.rowVersion })"
              >
                {{ t('actions.skip') }}
              </Button>
              <Button
                v-if="
                  tasksFor(phase.phase).length === 0 &&
                  phase.allowedActions.includes('create_task') &&
                  !taskDraftOpen[phase.phase]
                "
                :data-testid="`phase-create-${phase.phase}`"
                @click="taskDraftOpen[phase.phase] = true"
              >
                {{ t('requirement.createTask') }}
              </Button>
              <Button
                v-if="tasksFor(phase.phase).length === 0 && phase.blockerId && worker"
                variant="ghost"
                @click="clearBlocker(phase.blockerId)"
              >
                {{ t('requirement.clear') }}
              </Button>
            </div>
            <form
              v-if="
                phase.allowedActions.includes('create_task') &&
                (tasksFor(phase.phase).length > 0 || taskDraftOpen[phase.phase])
              "
              class="mt-3 grid w-full basis-full gap-2"
              @submit.prevent="createTask(phase.phase)"
            >
              <Label :for="`task-${phase.phase}`">{{ t('requirement.taskName') }}</Label>
              <Input
                :id="`task-${phase.phase}`"
                :model-value="taskName[phase.phase] ?? ''"
                required
                @update:model-value="taskName[phase.phase] = $event"
              />
              <Label :for="`done-${phase.phase}`">{{ t('requirement.doneWhen') }}</Label>
              <Input
                :id="`done-${phase.phase}`"
                :model-value="doneWhen[phase.phase] ?? ''"
                required
                @update:model-value="doneWhen[phase.phase] = $event"
              />
              <Button type="submit">{{ t('requirement.createTask') }}</Button>
            </form>
            <ul
              v-if="tasksFor(phase.phase).length"
              class="mt-3 w-full basis-full space-y-2 text-sm"
            >
              <li
                v-for="task in (tasks?.items ?? []).filter((item) => item.phase === phase.phase)"
                :key="task.id"
                class="rounded border border-line p-2"
              >
                <p>
                  <RouterLink :to="`/projects/${project}/tasks/${task.id}`"
                    >{{ task.code }} {{ task.name }}</RouterLink
                  >
                  ·
                  <span class="status status-compact" :data-status="task.status">
                    <StatusIcon :status="task.status" />
                    {{ t(`taskStatus.${task.status}`) }}
                  </span>
                  <span v-if="task.overdue" class="text-danger"> · {{ t('tasks.overdue') }}</span>
                </p>
                <p class="text-muted">
                  <ActorName
                    v-if="task.assigneeName"
                    :name="task.assigneeName"
                    :kind="task.assigneeKind"
                    :owner="task.assigneeOwner"
                  />
                  <template v-else>{{ t('tasks.unassigned') }}</template>
                  · {{ t('tasks.priority') }}
                  {{ task.priority }}
                  <template v-if="task.dueOn"> · {{ task.dueOn }}</template>
                </p>
                <p class="text-muted">{{ task.doneWhen }}</p>
                <div class="mt-1 flex flex-wrap gap-2">
                  <Button
                    v-if="task.allowedActions.includes('claim')"
                    @click="taskAction(task.id, 'claim')"
                  >
                    {{ t('actions.claim') }}
                  </Button>
                  <Button
                    v-if="task.allowedActions.includes('release')"
                    variant="ghost"
                    @click="taskAction(task.id, 'release')"
                  >
                    {{ t('actions.release') }}
                  </Button>
                  <template v-if="task.allowedActions.includes('complete')">
                    <Label :for="`evidence-${task.id}`">{{ t('requirement.evidence') }}</Label>
                    <Input
                      :id="`evidence-${task.id}`"
                      :model-value="evidence[task.id] ?? ''"
                      @update:model-value="evidence[task.id] = $event"
                    />
                    <Button @click="taskAction(task.id, 'complete')">{{
                      t('actions.complete')
                    }}</Button>
                  </template>
                  <Button
                    v-if="task.allowedActions.includes('cancel')"
                    variant="ghost"
                    @click="ask('cancel', { taskId: task.id, rowVersion: task.rowVersion })"
                  >
                    {{ t('actions.cancel') }}
                  </Button>
                </div>
              </li>
            </ul>
            <Button
              v-if="tasksFor(phase.phase).length > 0 && phase.blockerId && worker"
              class="mt-2"
              variant="ghost"
              @click="clearBlocker(phase.blockerId)"
            >
              {{ t('requirement.clear') }}
            </Button>
          </div>
        </div>
      </div>
      <div v-show="tab === 'reviews'">
        <ul class="space-y-2 text-sm">
          <li v-for="review in reviews?.items ?? []" :key="review.id">
            <RouterLink :to="`/projects/${project}/reviews/${review.id}`">
              {{ review.version }} · {{ t(`phase.${review.phase}`) }} ·
              {{ t(`reviewStatus.${review.status}`) }}
            </RouterLink>
          </li>
          <li v-if="(reviews?.items.length ?? 0) === 0" class="text-muted">
            {{ t('requirement.emptyReviews') }}
          </li>
        </ul>
      </div>
      <div v-show="tab === 'files'">
        <AttachmentList
          v-if="detail.id"
          :project="project"
          object-type="requirement"
          :paste-enabled="tab === 'files' && !reporting"
          :object-id="detail.id"
        />
      </div>
      <div v-show="tab === 'discussion'" class="space-y-2">
        <p
          v-if="commentQuery.data.value && comments.items.length === 0"
          class="text-sm text-muted"
          data-testid="discussion-empty"
        >
          {{ t('requirement.noDiscussion') }}
        </p>
        <ul class="space-y-2 text-sm">
          <li
            v-for="item in comments?.items ?? []"
            :key="item.id"
            class="rounded border border-line bg-white p-2"
          >
            <p class="text-muted">
              <ActorName :name="item.authorName" :kind="item.authorKind" :owner="item.ownerName" />
            </p>
            <p class="whitespace-pre-wrap">{{ item.body }}</p>
          </li>
        </ul>
        <p v-if="commentQuery.isFetchNextPageError.value" role="alert">
          {{ plainError(translate, commentQuery.error.value) }}
          <Button variant="ghost" @click="commentQuery.fetchNextPage()">{{
            t('actions.retry')
          }}</Button>
        </p>
        <Button
          v-else-if="commentQuery.hasNextPage.value"
          variant="ghost"
          :disabled="commentQuery.isFetchingNextPage.value"
          @click="commentQuery.fetchNextPage()"
        >
          {{ commentQuery.isFetchingNextPage.value ? t('states.loading') : t('actions.more') }}
        </Button>
        <CommentBox
          v-if="projectWritable(projectInfo?.status) && projectInfo?.myRole !== 'guest'"
          v-model="comment"
          :label="t('requirement.comment')"
          input-id="comment"
          @send="addComment"
        />
      </div>
      <div v-if="tab === 'history'" class="space-y-4" data-testid="revision">
        <template v-if="comparison">
          <label class="flex flex-wrap items-center gap-2 text-sm font-medium">
            {{ t('requirement.history') }}
            <select
              v-model="revisionIndex"
              class="max-w-full rounded-md border bg-white px-2 py-1.5"
            >
              <option
                v-for="(revision, i) in [...detail.revisions].reverse()"
                :key="revision.at"
                :value="i"
              >
                V{{ detail.revisions.length - i }} → V{{ detail.revisions.length - i + 1 }} ·
                {{ new Date(revision.at).toLocaleString() }}
              </option>
            </select>
          </label>
          <section
            v-for="field in comparison"
            :key="field.label"
            class="border-t border-line pt-3 text-sm"
          >
            <h3 class="mb-2 font-semibold">{{ field.label }}</h3>
            <div class="grid gap-3 sm:grid-cols-2">
              <div class="min-w-0 border-l-2 border-danger pl-3">
                <p class="mb-1 text-xs text-muted">{{ t('requirement.before') }}</p>
                <p class="whitespace-pre-wrap break-words">{{ field.before || '—' }}</p>
              </div>
              <div class="min-w-0 border-l-2 border-success pl-3">
                <p class="mb-1 text-xs text-muted">{{ t('requirement.after') }}</p>
                <p class="whitespace-pre-wrap break-words">{{ field.after || '—' }}</p>
              </div>
            </div>
          </section>
        </template>
        <p v-if="detail.revisions.length === 0" class="text-sm text-muted">
          {{ t('requirement.emptyHistory') }}
        </p>
      </div>
      <Alert v-if="error" class="mt-3">{{ plainError(translate, error) }}</Alert>
      <template #aside>
        <button type="button" class="prop" @click="openMove">
          <span class="text-muted">{{ t('requirements.version') }}</span>
          <span>{{ detail.version || t('states.none') }}</span>
        </button>
        <button type="button" class="prop" @click="editing = true">
          <span class="text-muted">{{ t('requirement.owner') }}</span>
          <span>{{
            humans.find((member) => member.userId === ownerId)?.name || t('states.none')
          }}</span>
        </button>
        <button type="button" class="prop" @click="editing = true">
          <span class="text-muted">{{ t('priority.label') }}</span>
          <span>{{ t(`priority.${priority}`) }}</span>
        </button>
        <button type="button" class="prop" @click="editing = true">
          <span class="text-muted">{{ t('requirement.points') }}</span>
          <span>{{ points || t('states.none') }}</span>
        </button>
        <button type="button" class="prop" @click="editing = true">
          <span class="text-muted">{{ t('requirement.source') }}</span>
          <span>{{
            source
              ? t(`requirement.source${source[0]?.toUpperCase()}${source.slice(1)}`)
              : t('states.none')
          }}</span>
        </button>
        <p class="prop" data-testid="req-raised">
          <span class="text-muted">{{ t('requirement.raisedBy') }}</span>
          <span>{{ raisedBy || t('states.none') }}</span>
        </p>
        <p class="prop" data-testid="req-confirmed-by">
          <span class="text-muted">{{ t('requirement.confirmedBy') }}</span>
          <span>{{ confirmedBy || t('states.none') }}</span>
        </p>
        <p class="prop" data-testid="req-via">
          <span class="text-muted">{{ t('requirement.confirmVia') }}</span>
          <span>{{ confirmVia || t('states.none') }}</span>
        </p>
        <p class="prop" data-testid="req-confirmed-at">
          <span class="text-muted">{{ t('requirement.confirmedAt') }}</span>
          <span>{{ showDate(detail.confirmedAt) || t('states.none') }}</span>
        </p>
        <p v-if="detail.createdAt" class="prop" data-testid="req-registered-at">
          <span class="text-muted">{{ t('requirement.registeredAt') }}</span>
          <span>{{ showDate(detail.createdAt) }}</span>
        </p>
        <p class="prop">
          <span class="text-muted">{{ t('requirement.doc') }}</span>
          <a v-if="docHref" :href="docHref">{{ docPath }}</a>
          <span v-else>{{ docPath || t('states.none') }}</span>
        </p>
        <p class="prop" data-testid="req-deployed">
          <span class="text-muted">{{ t('requirement.deployed') }}</span>
          <span>
            <template v-if="(detail.deployments ?? []).length === 0">{{
              t('states.none')
            }}</template>
            <span
              v-for="place in detail.deployments ?? []"
              :key="place.environment + place.deployedAt"
              class="block"
            >
              {{
                t('requirement.deployedItem', {
                  name: place.environment,
                  date: showDate(place.deployedAt).slice(5, 10),
                })
              }}
            </span>
          </span>
        </p>
      </template>
    </DetailPage>
    <BugIntake
      v-if="detail && canReport"
      :key="detail.id"
      v-model="reporting"
      :project="project"
      :people="members?.items.filter((item) => item.status === 'active') ?? []"
      :versions="versions?.items ?? []"
      :initial-version="detail.version"
      :initial-requirement="detail.code"
    />
    <Sheet :open="editing" :title="t('requirement.edit')" @close="!saving && (editing = false)">
      <form v-if="detail" id="edit-requirement" class="grid gap-3" @submit.prevent="save">
        <Label for="req-name">{{ t('board.name') }}</Label>
        <Input id="req-name" v-model="name" />
        <Label for="req-priority">{{ t('priority.label') }}</Label>
        <Select id="req-priority" v-model="priority">
          <option value="low">{{ t('priority.low') }}</option>
          <option value="medium">{{ t('priority.medium') }}</option>
          <option value="high">{{ t('priority.high') }}</option>
        </Select>
        <Label for="req-doc">{{ t('requirement.doc') }}</Label>
        <Input id="req-doc" v-model="docPath" />
        <Label for="req-owner">{{ t('requirement.owner') }}</Label>
        <Select id="req-owner" v-model="ownerId">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="member in humans" :key="member.id" :value="member.userId">
            {{ member.name }}
          </option>
        </Select>
        <Label for="req-body">{{ t('requirement.body') }}</Label>
        <RequirementBody
          v-if="detail.bodyLocked"
          id="req-body"
          :html="detail.bodyHtml"
          :images="imageUrls"
          aria-readonly="true"
        />
        <RequirementEditor
          v-else
          v-model="bodyText"
          :images="images.images"
          :saved="imageUrls"
          :disabled="saving"
          :placeholder="t('requirements.bodyHint')"
        />
        <Label for="req-acceptance">{{ t('requirement.acceptance') }}</Label>
        <Textarea
          id="req-acceptance"
          v-model="acceptance"
          rows="4"
          :disabled="detail.bodyLocked"
          :placeholder="t('requirement.acceptanceHint')"
        />
        <p v-if="detail.bodyLocked" class="text-sm text-muted">
          {{ t('requirement.lockedFields') }}
        </p>
        <Label for="req-points">{{ t('requirement.points') }}</Label>
        <Input id="req-points" v-model="points" type="number" min="0" step="0.5" />
        <Label for="req-source">{{ t('requirement.source') }}</Label>
        <Select id="req-source" v-model="source">
          <option value="">{{ t('states.notSet') }}</option>
          <option value="contract">{{ t('requirement.sourceContract') }}</option>
          <option value="meeting">{{ t('requirement.sourceMeeting') }}</option>
          <option value="chat">{{ t('requirement.sourceChat') }}</option>
          <option value="email">{{ t('requirement.sourceEmail') }}</option>
          <option value="verbal">{{ t('requirement.sourceVerbal') }}</option>
          <option value="other">{{ t('requirement.sourceOther') }}</option>
          <option value="import">{{ t('requirement.sourceImport') }}</option>
        </Select>
        <Label for="req-raised">{{ t('requirement.raisedBy') }}</Label>
        <Input id="req-raised" v-model="raisedBy" />
        <Label for="req-confirmed-by">{{ t('requirement.confirmedBy') }}</Label>
        <Input id="req-confirmed-by" v-model="confirmedBy" />
        <Label for="req-via">{{ t('requirement.confirmVia') }}</Label>
        <Input id="req-via" v-model="confirmVia" />
        <Label for="req-confirmed-at">{{ t('requirement.confirmedAt') }}</Label>
        <Input id="req-confirmed-at" v-model="confirmedAt" type="date" />
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" :disabled="saving" @click="editing = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" :pending="saving" form="edit-requirement">{{
          t('actions.save')
        }}</Button>
      </template>
    </Sheet>
    <Dialog :open="blockerOpen" :title="t('blockers.report')" @close="blockerOpen = false">
      <form id="report-requirement-blocker" class="space-y-3" @submit.prevent="reportBlocker">
        <Label for="block-summary">{{ t('requirement.summary') }}</Label>
        <Input id="block-summary" v-model="summary" />
        <Label for="block-wait">{{ t('requirement.waiting') }}</Label>
        <Input id="block-wait" v-model="waiting" />
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="blockerOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="report-requirement-blocker">{{ t('blockers.report') }}</Button>
      </template>
    </Dialog>
    <RequestReviewDialog
      :open="reviewOpen"
      :project="project"
      :version="detail?.version ?? ''"
      :phase="currentPhaseRow?.phase ?? ''"
      :rows="requestRows"
      :can-manage="canManage"
      @close="reviewOpen = false"
      @created="asked"
    />
    <Dialog :open="moveOpen" :title="t('requirement.move')" @close="moveOpen = false">
      <form id="move-requirement" class="space-y-3" @submit.prevent="moveRequirement">
        <Label for="move-version">{{ t('requirements.version') }}</Label>
        <Select id="move-version" v-model="moveTarget">
          <option value="">{{ t('requirement.backToPool') }}</option>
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
        <Button variant="ghost" type="button" @click="moveOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button
          type="submit"
          form="move-requirement"
          :disabled="moveNeedsReason && moveReason.trim() === ''"
          >{{ t('requirement.move') }}</Button
        >
      </template>
    </Dialog>
    <ReasonDialog
      v-model:open="reasonOpen"
      v-model:reason="reason"
      :title="
        pendingAction?.kind === 'cancel'
          ? t('task.cancel')
          : pendingAction?.kind === 'skip'
            ? t('actions.skip')
            : t('actions.forceStart')
      "
      :action="
        pendingAction?.kind === 'cancel'
          ? t('task.cancel')
          : pendingAction?.kind === 'skip'
            ? t('actions.skip')
            : t('actions.forceStart')
      "
      :error="reasonError"
      @confirm="confirmReason"
    />
  </AsyncState>
</template>
