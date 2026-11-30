<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import RadioGroup from '@/components/ui/radio-group.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showDate } from '@/lib/date'
import { errorText } from '@/lib/errors'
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

async function vote() {
  if (!canVote.value || !review.value) return
  if (!window.confirm(translate('review.confirmVote'))) return
  error.value = null
  try {
    await call(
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
  } catch (err) {
    error.value = err
  }
}

async function withdraw() {
  if (!window.confirm(translate('review.confirmWithdraw'))) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/reviews/{reviewId}/withdraw', {
        params: { path: { project: project.value, reviewId: reviewId.value } },
      }),
    )
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ProjectHeader :code="project" />
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <section v-if="review" class="mx-auto max-w-3xl space-y-5 p-6">
      <h1 class="text-2xl font-semibold">
        {{ t('review.title') }} · {{ review.version }} · {{ t(`phase.${review.phase}`) }}
      </h1>
      <p class="text-sm">
        {{ t('review.applicant') }}
        <ActorName
          :name="review.applicantName"
          :kind="review.applicantKind"
          :owner="review.ownerName"
        />
        {{ showDate(review.createdAt) }}
      </p>
      <p>
        <span class="font-medium">{{ t('review.status') }}</span>
        {{ t(`reviewStatus.${review.status}`) }}
      </p>
      <p>
        <span class="font-medium">{{ t('review.issues') }}</span>
        {{ review.issues || t('states.none') }}
      </p>
      <p>
        <span class="font-medium">{{ t('review.deadline') }}</span>
        {{ review.deadline || t('states.none') }}
      </p>
      <p>
        <span class="font-medium">{{ t('review.selfCheck') }}</span> {{ review.selfCheck }}
      </p>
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
          </li>
        </ul>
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
        class="space-y-3 rounded-lg border bg-white p-4"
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
      <Button v-if="review.allowedActions.includes('withdraw')" variant="ghost" @click="withdraw">{{
        t('actions.withdraw')
      }}</Button>
    </section>
  </AsyncState>
</template>
