<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import ArtifactLink from '@/components/ArtifactLink.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import RadioGroup from '@/components/ui/radio-group.vue'
import Textarea from '@/components/ui/textarea.vue'
import { shortCommit } from '@/lib/commit'
import { showDateTime, showMonthDay, showWhen } from '@/lib/date'
import { confirm } from '@/lib/confirm'
import { plainError } from '@/lib/errors'
import { notify, succeeded } from '@/lib/toast'

const verdicts = ['pass', 'conditional', 'reject']
const checkResults = ['pass', 'fail', 'na']

const route = useRoute()
const { t, locale } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const reviewId = computed(() => String(route.params.reviewId))
const conclusion = ref('')
const comment = ref('')
const issues = ref('')
const deadline = ref('')
const checks = reactive<Record<string, string>>({})
const openChecks = reactive<Record<string, boolean>>({})
const error = ref<unknown>(null)

const {
  data: review,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'review', reviewId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews/{reviewId}', {
        params: { path: { project: project.value, reviewId: reviewId.value } },
      }),
    ),
})

function repoDocTo(path: string) {
  const encoded = path
    .split('/')
    .map((part) => encodeURIComponent(part))
    .join('/')
  return `/projects/${project.value}/repo-docs/${encoded}`
}

function fileSyncTime(value: string | undefined) {
  return value ? showDateTime(value) : '—'
}

function fileNow(commit: string | undefined) {
  if (!commit) return ''
  return translate('review.fileNow', { commit: shortCommit(commit) })
}

const filesCompared = computed(() =>
  (review.value?.items ?? []).find((item) => (item.files?.length ?? 0) > 0),
)

const canVote = computed(() => {
  if (!verdicts.includes(conclusion.value)) return false
  if (conclusion.value === 'reject' && comment.value.trim() === '') return false
  return (review.value?.criteria ?? []).every((text) => checkResults.includes(checks[text] ?? ''))
})
const rejectCommentError = computed(() => {
  const err = error.value
  return (
    err instanceof ApiError &&
    err.code === 'REASON_REQUIRED' &&
    err.details.some((item) => item.location === 'body.comment')
  )
})

function neighborStatus(status: string) {
  if (status === 'rejected') return translate('conclusion.reject')
  const key = `reviewStatus.${status}`
  const text = translate(key)
  return text === key ? status : text
}

function markAllPass() {
  for (const text of review.value?.criteria ?? []) checks[text] = 'pass'
}

function checkSummary(rows: { result: string }[]) {
  const pass = rows.filter((row) => row.result === 'pass').length
  const fail = rows.filter((row) => row.result === 'fail').length
  const na = rows.filter((row) => row.result === 'na').length
  if (rows.length > 0 && pass === rows.length) {
    return translate('review.checksAll', { count: rows.length })
  }
  const parts: string[] = []
  if (pass) parts.push(translate('review.checksPass', { count: pass }))
  if (fail) parts.push(translate('review.checksFail', { count: fail }))
  if (na) parts.push(translate('review.checksNa', { count: na }))
  return parts.join(listSep())
}

function listSep() {
  return locale.value === 'en' ? ', ' : '、'
}

function shownChecks(ballot: { userId: string; checks: { text: string; result: string }[] }) {
  if (openChecks[ballot.userId]) return ballot.checks
  return ballot.checks.filter((row) => row.result === 'fail')
}

function resolvedNotes(row: {
  phase: string
  items: { requirement: string; resolvedBugs?: string[] }[]
}) {
  if (row.phase !== 'testing' && row.phase !== 'release') return []
  return row.items
    .map((item) => ({ requirement: item.requirement, bugs: item.resolvedBugs ?? [] }))
    .filter((item) => item.bugs.length > 0)
}

function gapFor(code: string) {
  return (review.value?.testGaps ?? []).find((gap) => gap.requirement === code)
}

type TestingFactRow = {
  requirement: string
  name: string
  run?: string
  caseCount: number
  passed: number
  failed: number
  skipped: number
  pending: number
  passRate: number
  openBugs: number
}

type TestingCompare = {
  fact: TestingFactRow
  live: TestingFactRow | null
  compare: boolean
}

const testingRows = computed(() => {
  const row = review.value
  if (!row || (row.phase !== 'testing' && row.phase !== 'release')) return []
  const live = row.testing ?? []
  const approved = row.approvedTesting ?? []
  if (approved.length > 0) {
    return approved.map((fact) => ({
      fact,
      live: live.find((item) => item.requirement === fact.requirement) ?? null,
      compare: true,
    }))
  }
  return live.map((fact) => ({ fact, live: null, compare: false }))
})

const testingCaption = computed(() =>
  (review.value?.approvedTesting?.length ?? 0) > 0 ? String(t('review.approvedCaption')) : '',
)

function rateOf(fact: TestingFactRow | null) {
  if (!fact || fact.passed + fact.failed === 0) return String(t('review.noRate'))
  return `${fact.passRate}%`
}

function countChanged(row: TestingCompare, key: 'caseCount' | 'skipped' | 'pending' | 'openBugs') {
  if (!row.compare) return false
  if (!row.live) return true
  return row.fact[key] !== row.live[key]
}

function countNote(row: TestingCompare, key: 'caseCount' | 'skipped' | 'pending' | 'openBugs') {
  if (!countChanged(row, key)) return ''
  const value = row.live ? row.live[key] : t('review.noRate')
  return String(t('review.nowValue', { value }))
}

function rateChanged(row: TestingCompare) {
  if (!row.compare) return false
  if (!row.live) return true
  return rateOf(row.fact) !== rateOf(row.live)
}

function rateNote(row: TestingCompare) {
  if (!rateChanged(row)) return ''
  return String(t('review.nowValue', { value: rateOf(row.live) }))
}

function noted(text: string, note: string) {
  const parts = [{ text, muted: false }]
  if (note) parts.push({ text: ` ${note}`, muted: true })
  return parts
}

function rateParts(row: TestingCompare) {
  return [
    ...noted(rateOf(row.fact), rateNote(row)),
    ...noted(
      ` · ${t('review.skippedCount', { count: row.fact.skipped })}`,
      countNote(row, 'skipped'),
    ),
    ...noted(
      ` · ${t('review.pendingCount', { count: row.fact.pending })}`,
      countNote(row, 'pending'),
    ),
  ]
}

function reviewSubject() {
  const row = review.value
  const codes = (row?.items ?? []).map((item) => item.requirement).filter(Boolean)
  return {
    code: codes.join(listSep()) || row?.version || '',
    phase: translate(`phase.${row?.phase ?? ''}`),
  }
}

function voteTitle() {
  const row = review.value
  const codes = (row?.items ?? []).map((item) => item.requirement).filter(Boolean)
  const phase = translate(`phase.${row?.phase ?? ''}`)
  if (codes.length > 3) return translate('review.confirmVoteMany', { count: codes.length, phase })
  return translate('review.confirmVoteTitle', reviewSubject())
}

async function vote() {
  if (!canVote.value || !review.value) return
  const ok = await confirm({
    title: voteTitle(),
    body: translate('review.confirmVoteBody', {
      conclusion: translate(`conclusion.${conclusion.value}`),
    }),
    action: translate('review.submitVote'),
  })
  if (!ok) return
  error.value = null
  try {
    const result = await call(
      api.POST('/api/projects/{project}/reviews/{reviewId}/votes', {
        params: { path: { project: project.value, reviewId: reviewId.value } },
        body: {
          conclusion: conclusion.value,
          ...(comment.value ? { comment: comment.value } : {}),
          ...(issues.value ? { issues: issues.value } : {}),
          ...(deadline.value ? { deadline: deadline.value } : {}),
          checks: review.value.criteria.map((text) => ({
            text,
            result: checks[text] ?? '',
          })),
        },
      }),
    )
    await invalidateProject(project.value)
    if (result.status === 'passed') {
      const codes = result.items.map((item) => item.requirement).filter(Boolean)
      const phase = translate(`phase.${result.phase}`)
      notify(
        codes.length > 3
          ? translate('review.passedMany', { count: codes.length, phase })
          : translate('review.passedStamp', {
              code: codes.join(listSep()) || result.version,
              phase,
            }),
        { stamp: true },
      )
      return
    }
    succeeded(translate('done.voted'))
  } catch (err) {
    error.value = err
  }
}

async function exportReport() {
  if (!review.value) return
  error.value = null
  try {
    const response = await fetch(
      `/api/projects/${project.value}/reviews/${review.value.id}/report`,
      { credentials: 'same-origin' },
    )
    if (!response.ok) {
      const payload = (await response.json().catch(() => null)) as {
        error?: { code?: string; message?: string }
      } | null
      throw new ApiError(
        response.status,
        payload?.error?.code ?? 'UNKNOWN',
        payload?.error?.message ?? response.statusText,
      )
    }
    window.open(URL.createObjectURL(await response.blob()), '_blank', 'noopener')
  } catch (err) {
    error.value = err
  }
}

async function withdraw() {
  const ok = await confirm({
    title: translate('review.confirmWithdrawTitle', reviewSubject()),
    body: translate('review.confirmWithdrawBody'),
    action: translate('actions.withdraw'),
    danger: true,
  })
  if (!ok) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/reviews/{reviewId}/withdraw', {
        params: { path: { project: project.value, reviewId: reviewId.value } },
      }),
    )
    succeeded(translate('review.withdrew'))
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
    :missing-to="`/projects/${project}/reviews`"
    :missing-label="t('review.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="review"
      :crumbs="[
        { label: t('nav.reviews'), to: `/projects/${project}/reviews` },
        { label: review.version },
      ]"
    >
      <template #title>
        <h1 class="text-xl font-semibold text-ink">
          {{ t('review.title') }} · {{ review.version }} · {{ t(`phase.${review.phase}`) }}
        </h1>
        <p class="mt-1 text-sm text-muted">
          {{ t('review.applicant') }}
          <ActorName
            :name="review.applicantName"
            :kind="review.applicantKind"
            :owner="review.ownerName"
          />
          {{ showWhen(review.createdAt, new Date(), t('time.yesterday')) }}
        </p>
        <p v-if="review.previous" class="mt-1 text-sm">
          <RouterLink
            data-testid="review-previous"
            :to="`/projects/${project}/reviews/${review.previous.id}`"
          >
            {{
              t('review.previous', {
                status: neighborStatus(review.previous.status),
                date: showMonthDay(review.previous.createdAt),
              })
            }}
          </RouterLink>
        </p>
        <p v-if="review.next" class="mt-1 text-sm">
          <RouterLink
            data-testid="review-next"
            :to="`/projects/${project}/reviews/${review.next.id}`"
          >
            {{
              t('review.next', {
                status: neighborStatus(review.next.status),
                date: showMonthDay(review.next.createdAt),
              })
            }}
          </RouterLink>
        </p>
      </template>
      <template #actions>
        <Button
          type="button"
          data-testid="review-export"
          :variant="review.allowedActions.includes('vote') ? 'ghost' : undefined"
          @click="exportReport"
        >
          {{ t('review.export') }}
        </Button>
        <Button v-if="review.allowedActions.includes('withdraw')" variant="ghost" @click="withdraw">
          {{ t('actions.withdraw') }}
        </Button>
      </template>
      <template #aside>
        <dl class="space-y-3 py-3 text-sm">
          <div>
            <dt class="text-muted">{{ t('review.status') }}</dt>
            <dd>{{ t(`reviewStatus.${review.status}`) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('review.issues') }}</dt>
            <dd>{{ review.issues || t('states.none') }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('review.deadline') }}</dt>
            <dd>{{ review.deadline || t('states.none') }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('review.selfCheck') }}</dt>
            <dd>{{ review.selfCheck }}</dd>
          </div>
        </dl>
      </template>
      <div class="space-y-5">
        <section>
          <h2 class="font-medium">{{ t('review.coverage') }}</h2>
          <ul class="mt-2 space-y-2 text-sm">
            <li v-for="item in review.items" :key="item.requirement">
              <RouterLink :to="`/projects/${project}/requirements/${item.requirement}`"
                >{{ item.requirement }} {{ item.name }}</RouterLink
              >
              <ul>
                <li v-for="link in item.links" :key="link">
                  <ArtifactLink :href="link" />
                </li>
              </ul>
              <ul v-if="item.files?.length" class="mt-1 space-y-1" data-testid="review-files">
                <li
                  v-for="file in item.files"
                  :key="file.path"
                  class="flex flex-wrap items-center gap-x-2 gap-y-1"
                >
                  <RouterLink
                    v-if="file.status !== 'deleted'"
                    class="underline"
                    :to="repoDocTo(file.path)"
                    >{{ file.title || file.path }}</RouterLink
                  >
                  <span v-else class="text-muted line-through">{{ file.title || file.path }}</span>
                  <span v-if="file.commit" class="commit-ref" :title="file.commit">{{
                    shortCommit(file.commit)
                  }}</span>
                  <span
                    v-if="file.status === 'changed'"
                    class="status"
                    data-status="pending_review"
                    data-testid="review-file-changed"
                    :title="fileNow(file.currentCommit)"
                  >
                    {{ t('review.fileChanged') }}
                  </span>
                  <span
                    v-else-if="file.status === 'deleted'"
                    class="status"
                    data-status="blocked"
                    data-testid="review-file-deleted"
                  >
                    {{ t('review.fileDeleted') }}
                  </span>
                  <span
                    v-else-if="file.status === 'added'"
                    class="status"
                    data-testid="review-file-added"
                  >
                    {{ t('review.fileAdded') }}
                  </span>
                </li>
              </ul>
              <ul v-if="item.tasks?.length" class="mt-2 space-y-2" data-testid="review-tasks">
                <li v-for="task in item.tasks" :key="task.ref">
                  <RouterLink
                    class="underline"
                    :to="`/projects/${project}/tasks/${encodeURIComponent(task.ref)}`"
                    >{{ task.ref }}</RouterLink
                  >
                  {{ task.name }}
                  <ActorName
                    v-if="task.assigneeName"
                    :name="task.assigneeName"
                    :kind="task.assigneeKind"
                    :owner="task.assigneeOwner"
                  />
                  <span v-else>—</span>
                  {{ t(`taskStatus.${task.status}`) }}
                  <p>{{ t('review.doneWhen', { text: task.doneWhen || '—' }) }}</p>
                  <p class="whitespace-pre-wrap">
                    {{ t('review.evidence', { text: task.evidence || '—' }) }}
                  </p>
                </li>
              </ul>
              <p v-if="item.noAcceptance" class="text-sm text-warning" data-testid="no-acceptance">
                {{ t('review.noAcceptance') }}
              </p>
              <p v-if="gapFor(item.requirement)" class="text-sm text-danger" data-testid="test-gap">
                {{
                  gapFor(item.requirement)?.kind === 'none'
                    ? t('review.gapNone', { code: item.requirement })
                    : t('review.gapNotRun', {
                        code: item.requirement,
                        count: gapFor(item.requirement)?.count ?? 0,
                      })
                }}
              </p>
              <p
                v-if="item.masterDocHint"
                class="text-sm"
                :class="item.masterDocHint.state === 'updated' ? 'text-success' : 'text-danger'"
                data-testid="master-doc-hint"
              >
                <template v-if="item.masterDocHint.state === 'updated'">
                  {{
                    t('review.hintUpdated', {
                      kind: t(`master-docs.kind.${item.masterDocHint.kind}`),
                      from: item.masterDocHint.from,
                      to: item.masterDocHint.to,
                    })
                  }}
                  <RouterLink
                    v-if="item.masterDocHint.from >= 1 && item.masterDocHint.to >= 1"
                    class="ml-1 underline"
                    :to="`/projects/${project}/master-docs/compare?kind=${item.masterDocHint.kind}&leftVersion=${item.masterDocHint.from}&rightVersion=${item.masterDocHint.to}`"
                  >
                    {{ t('review.compare') }}
                  </RouterLink>
                </template>
                <template v-else>
                  {{
                    t('review.hintMissing', {
                      kind: t(`master-docs.kind.${item.masterDocHint.kind}`),
                    })
                  }}
                </template>
              </p>
            </li>
          </ul>
          <ul
            v-if="resolvedNotes(review).length"
            class="mt-3 space-y-1 text-sm text-danger"
            data-testid="resolved-bugs"
          >
            <li v-for="item in resolvedNotes(review)" :key="item.requirement">
              {{
                t('review.resolvedBugs', {
                  code: item.requirement,
                  count: item.bugs.length,
                  bugs: item.bugs.join(listSep()),
                })
              }}
            </li>
          </ul>
          <p v-if="filesCompared" class="mt-2 text-xs text-muted" data-testid="review-file-sync">
            {{ t('review.filesCompared', { time: fileSyncTime(filesCompared.syncedAt) }) }}
          </p>
          <p
            v-if="filesCompared?.syncFailedAt"
            class="mt-1 text-xs text-warning"
            data-testid="review-file-sync-failed"
          >
            {{
              t('review.syncFailed', {
                failed: fileSyncTime(filesCompared.syncFailedAt),
                synced: fileSyncTime(filesCompared.syncedAt),
              })
            }}
          </p>
        </section>
        <section
          v-if="review.status === 'pending' && (review.currentDocs ?? []).length"
          data-testid="current-docs"
        >
          <h2 class="font-medium">{{ t('review.currentDocs') }}</h2>
          <ul class="mt-2 space-y-1 text-sm">
            <li v-for="doc in review.currentDocs" :key="doc.kind">
              <RouterLink
                v-if="doc.version > 0"
                class="underline"
                :to="`/projects/${project}/master-docs?kind=${doc.kind}&version=${doc.version}`"
              >
                {{ t(`master-docs.kind.${doc.kind}`) }}
                {{ t('master-docs.version', { version: doc.version }) }}
              </RouterLink>
              <span v-else>{{ t(`master-docs.kind.${doc.kind}`) }} —</span>
            </li>
          </ul>
        </section>
        <section v-if="(review.approvedDocs ?? []).length" data-testid="approved-docs">
          <h2 class="font-medium">{{ t('review.approvedDocs') }}</h2>
          <ul class="mt-2 space-y-1 text-sm">
            <li v-for="doc in review.approvedDocs" :key="doc.kind">
              <RouterLink
                v-if="doc.version > 0"
                class="underline"
                :to="`/projects/${project}/master-docs?kind=${doc.kind}&version=${doc.version}`"
              >
                {{ t(`master-docs.kind.${doc.kind}`) }}
                {{ t('master-docs.version', { version: doc.version }) }}
              </RouterLink>
              <span v-else>{{ t(`master-docs.kind.${doc.kind}`) }} —</span>
            </li>
          </ul>
        </section>
        <section
          v-if="review.phase === 'testing' || review.phase === 'release'"
          data-testid="review-testing"
        >
          <h2 class="font-medium">{{ t('review.testing') }}</h2>
          <div :data-testid="testingCaption ? 'testing-approved' : 'testing-live'">
            <p v-if="testingCaption" class="mt-2 text-sm text-muted" data-testid="testing-caption">
              {{ testingCaption }}
            </p>
            <p v-if="testingRows.length === 0" class="mt-2 text-sm text-muted">
              {{ t('review.testingEmpty') }}
            </p>
            <table v-else class="mt-2 w-full text-sm">
              <thead>
                <tr class="border-b text-left">
                  <th class="p-2">{{ t('review.coverage') }}</th>
                  <th class="p-2">{{ t('review.caseCount') }}</th>
                  <th class="p-2">{{ t('nav.runs') }}</th>
                  <th class="p-2">{{ t('review.passRate') }}</th>
                  <th class="p-2">{{ t('review.openBugs') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in testingRows" :key="row.fact.requirement" class="border-b">
                  <td class="p-2">{{ row.fact.requirement }} {{ row.fact.name }}</td>
                  <td class="p-2">
                    {{ row.fact.caseCount
                    }}<span v-if="countNote(row, 'caseCount')" class="text-muted">
                      {{ countNote(row, 'caseCount') }}</span
                    >
                  </td>
                  <td class="p-2">
                    <RouterLink
                      v-if="row.fact.run"
                      class="underline"
                      :to="`/projects/${project}/test-runs/${row.fact.run}`"
                      >{{ row.fact.run }}</RouterLink
                    >
                    <span v-else>{{ t('review.noRun') }}</span>
                  </td>
                  <td class="p-2">
                    <span
                      v-for="(part, index) in rateParts(row)"
                      :key="index"
                      :class="part.muted ? 'text-muted' : undefined"
                      >{{ part.text }}</span
                    >
                  </td>
                  <td class="p-2">
                    {{ row.fact.openBugs
                    }}<span v-if="countNote(row, 'openBugs')" class="text-muted">
                      {{ countNote(row, 'openBugs') }}</span
                    >
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section v-if="review.phase === 'release'" data-testid="review-release">
          <h2 class="font-medium">{{ t('review.production') }}</h2>
          <p
            v-if="(review.productionDeployments ?? []).length === 0"
            class="mt-2 text-sm text-muted"
          >
            {{ t('review.productionEmpty') }}
          </p>
          <table v-else class="mt-2 w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('review.environment') }}</th>
                <th class="p-2">{{ t('review.when') }}</th>
                <th class="p-2">{{ t('review.result') }}</th>
                <th class="p-2">{{ t('review.versionCommit') }}</th>
                <th class="p-2">{{ t('review.actor') }}</th>
                <th class="p-2">{{ t('review.note') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in review.productionDeployments" :key="item.id" class="border-b">
                <td class="whitespace-nowrap p-2">{{ item.environment }}</td>
                <td class="whitespace-nowrap p-2">
                  {{ showDateTime(item.deployedAt) }}
                </td>
                <td class="whitespace-nowrap p-2">
                  {{ t(`environments.results.${item.result}`) }}
                </td>
                <td class="whitespace-nowrap p-2">
                  <template v-if="item.version || item.commit">
                    <span v-if="item.version">{{ item.version }}</span>{{
                      item.version && item.commit ? ' ' : ''
                    }}<span
                      v-if="item.commit"
                      class="commit-ref"
                      data-testid="release-commit"
                      :title="item.commit"
                      >{{ shortCommit(item.commit) }}</span
                    >
                  </template>
                  <template v-else>—</template>
                </td>
                <td class="whitespace-nowrap p-2">
                  <ActorName
                    v-if="item.actorName"
                    :name="item.actorName"
                    :kind="item.actorKind"
                    :owner="item.actorOwner"
                  />
                  <span v-else>—</span>
                </td>
                <td class="whitespace-pre-wrap p-2">{{ item.note || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </section>
        <section>
          <h2 class="font-medium">{{ t('review.approvers') }}</h2>
          <ul class="mt-2 space-y-3 text-sm">
            <li v-for="ballot in review.approvers" :key="ballot.userId">
              <p>{{ ballot.name }} · {{ t(`conclusion.${ballot.conclusion || 'pending'}`) }}</p>
              <p v-if="ballot.comment" class="whitespace-pre-wrap">{{ ballot.comment }}</p>
              <template v-if="ballot.checks?.length">
                <button
                  type="button"
                  class="text-primary"
                  data-testid="check-summary"
                  @click="openChecks[ballot.userId] = !openChecks[ballot.userId]"
                >
                  {{ checkSummary(ballot.checks) }}
                </button>
                <ul v-if="shownChecks(ballot).length">
                  <li v-for="(check, index) in shownChecks(ballot)" :key="`${index}-${check.text}`">
                    {{ check.text }} · {{ t(`conclusion.${check.result || 'pending'}`) }}
                  </li>
                </ul>
              </template>
              <p v-if="ballot.issues">{{ t('review.issues') }} {{ ballot.issues }}</p>
              <p v-if="ballot.deadline">{{ t('review.deadline') }} {{ ballot.deadline }}</p>
            </li>
          </ul>
        </section>
        <form
          v-if="review.allowedActions.includes('vote')"
          class="space-y-3 rounded-lg border border-line bg-white p-4"
          @submit.prevent="vote"
        >
          <div class="flex items-center justify-between gap-3">
            <h2 class="font-medium">{{ t('review.criteria') }}</h2>
            <Button type="button" variant="ghost" data-testid="mark-all-pass" @click="markAllPass">
              {{ t('review.markAllPass') }}
            </Button>
          </div>
          <RadioGroup v-for="(text, index) in review.criteria" :key="text">
            <legend>{{ text }}</legend>
            <div class="flex flex-wrap gap-4">
              <label v-for="result in checkResults" :key="result" class="text-sm">
                <input
                  v-model="checks[text]"
                  type="radio"
                  :name="`criterion-${index}`"
                  :value="result"
                />
                {{ t(`conclusion.${result}`) }}
              </label>
            </div>
          </RadioGroup>
          <RadioGroup>
            <legend>{{ t('review.verdict') }}</legend>
            <label v-for="item in verdicts" :key="item" class="block text-sm">
              <input v-model="conclusion" type="radio" name="conclusion" :value="item" />
              {{ t(`conclusion.${item}`) }}
            </label>
          </RadioGroup>
          <template v-if="conclusion === 'conditional'">
            <Label for="issues">{{ t('review.issues') }}</Label>
            <Textarea id="issues" v-model="issues" rows="2" />
            <Label for="deadline">{{ t('review.deadline') }}</Label>
            <Input id="deadline" v-model="deadline" type="date" />
          </template>
          <Label for="vote-comment">
            {{ t('review.comment') }}
            <span v-if="conclusion === 'reject'" class="field-required">{{
              t('review.required')
            }}</span>
          </Label>
          <p v-if="conclusion === 'reject'" class="text-sm text-muted">
            {{ t('review.rejectNeedsComment') }}
          </p>
          <Textarea id="vote-comment" v-model="comment" rows="3" />
          <p
            v-if="rejectCommentError"
            class="text-sm text-danger"
            data-testid="reject-comment-error"
          >
            {{ t('review.rejectNeedsComment') }}
          </p>
          <Alert v-if="error && !rejectCommentError">{{ plainError(translate, error) }}</Alert>
          <Button type="submit" :disabled="!canVote">{{ t('review.submitVote') }}</Button>
        </form>
        <Alert v-else-if="error">{{ plainError(translate, error) }}</Alert>
        <AttachmentList :project="project" object-type="review" :object-id="review.id" />
      </div>
    </DetailPage>
  </AsyncState>
</template>
