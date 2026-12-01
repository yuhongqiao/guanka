<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import RadioGroup from '@/components/ui/radio-group.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { confirm } from '@/lib/confirm'
import { errorText } from '@/lib/errors'
import { notify, succeeded } from '@/lib/toast'
import { safeHref } from '@/lib/href'

const verdicts = ['pass', 'conditional', 'reject']
const checkResults = ['pass', 'fail', 'na']

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const reviewId = computed(() => String(route.params.reviewId))
const conclusion = ref('')
const comment = ref('')
const issues = ref('')
const deadline = ref('')
const checks = reactive<Record<string, string>>({})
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

const canVote = computed(() => {
  if (!verdicts.includes(conclusion.value)) return false
  return (review.value?.criteria ?? []).every((text) => checkResults.includes(checks[text] ?? ''))
})

function reviewSubject() {
  const row = review.value
  const codes = (row?.items ?? []).map((item) => item.requirement).filter(Boolean)
  return {
    code: codes.join('、') || row?.version || '',
    phase: translate(`phase.${row?.phase ?? ''}`),
  }
}

async function vote() {
  if (!canVote.value || !review.value) return
  const ok = await confirm({
    title: translate('review.confirmVoteTitle', reviewSubject()),
    body: translate('review.confirmVoteBody'),
    action: translate('actions.vote'),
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
      notify(
        translate('review.passedStamp', {
          code: codes.join('、') || result.version,
          phase: translate(`phase.${result.phase}`),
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
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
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
      </template>
      <template #actions>
        <Button type="button" data-testid="review-export" @click="exportReport">{{
          t('review.export')
        }}</Button>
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
                  <a v-if="safeHref(link)" :href="safeHref(link)">{{ link }}</a>
                  <span v-else>{{ link }}</span>
                </li>
              </ul>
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
        <section v-if="review.phase === 'testing'" data-testid="review-testing">
          <h2 class="font-medium">{{ t('review.testing') }}</h2>
          <p v-if="(review.testing ?? []).length === 0" class="mt-2 text-sm text-muted">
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
              <tr v-for="fact in review.testing" :key="fact.requirement" class="border-b">
                <td class="p-2">{{ fact.requirement }} {{ fact.name }}</td>
                <td class="p-2">{{ fact.caseCount }}</td>
                <td class="p-2">
                  <RouterLink
                    v-if="fact.run"
                    class="underline"
                    :to="`/projects/${project}/test-runs/${fact.run}`"
                    >{{ fact.run }}</RouterLink
                  >
                  <span v-else>{{ t('review.noRun') }}</span>
                </td>
                <td class="p-2">
                  {{
                    t('review.rateDetail', {
                      rate:
                        fact.passed + fact.failed === 0 ? t('review.noRate') : `${fact.passRate}%`,
                      skipped: fact.skipped,
                      pending: fact.pending,
                    })
                  }}
                </td>
                <td class="p-2">{{ fact.openBugs }}</td>
              </tr>
            </tbody>
          </table>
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
                <th class="p-2">{{ t('review.production') }}</th>
                <th class="p-2">{{ t('requirements.version') }}</th>
                <th class="p-2">{{ t('review.coverage') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in review.productionDeployments" :key="item.id" class="border-b">
                <td class="p-2">{{ item.environment }}</td>
                <td class="p-2">{{ item.version || '—' }} {{ item.commit }}</td>
                <td class="p-2">
                  <span v-for="req in item.requirements" :key="req.code" class="mr-2"
                    >{{ req.code }} {{ req.name }}</span
                  >
                </td>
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
              <ul v-if="ballot.checks?.length">
                <li v-for="(check, index) in ballot.checks" :key="`${index}-${check.text}`">
                  {{ check.text }} · {{ t(`conclusion.${check.result || 'pending'}`) }}
                </li>
              </ul>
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
          <h2 class="font-medium">{{ t('review.criteria') }}</h2>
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
          <Label for="vote-comment">{{ t('review.comment') }}</Label>
          <Textarea id="vote-comment" v-model="comment" rows="3" />
          <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
          <Button type="submit" :disabled="!canVote">{{ t('actions.vote') }}</Button>
        </form>
        <Alert v-else-if="error">{{ errorText(translate, error) }}</Alert>
        <AttachmentList :project="project" object-type="review" :object-id="review.id" />
      </div>
    </DetailPage>
  </AsyncState>
</template>
