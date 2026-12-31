<script setup lang="ts">
import RetestBadges from '@/components/RetestBadges.vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type Step = { action: string; expected: string }

const kinds = ['functional', 'api', 'performance', 'security', 'other'] as const
const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const code = computed(() => String(route.params.case ?? ''))
const error = ref<unknown>(null)
const showEdit = ref(false)
const form = reactive({
  title: '',
  requirement: '',
  kind: 'functional',
  priority: '3',
  precondition: '',
  status: 'active',
  rowVersion: 1,
})
const steps = ref<Step[]>([{ action: '', expected: '' }])

const {
  data: item,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'cases', code.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/cases/{case}', {
        params: { path: { project: project.value, case: code.value } },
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

const canEdit = computed(() => item.value?.allowedActions.includes('edit') ?? false)

watch(item, (value) => {
  if (!value || showEdit.value) return
  form.title = value.title
  form.requirement = value.requirement
  form.kind = value.kind
  form.priority = String(value.priority)
  form.precondition = value.precondition ?? ''
  form.status = value.status
  form.rowVersion = value.rowVersion
  steps.value = value.steps.map((step) => ({ action: step.action, expected: step.expected }))
})

function resultLabel(value: string) {
  if (
    value === 'pass' ||
    value === 'fail' ||
    value === 'blocked' ||
    value === 'skipped' ||
    value === 'pending'
  ) {
    return t(`case.resultValue.${value}`)
  }
  return value || t('case.resultValue.pending')
}

function openEdit() {
  error.value = null
  if (!item.value) return
  form.title = item.value.title
  form.requirement = item.value.requirement
  form.kind = item.value.kind
  form.priority = String(item.value.priority)
  form.precondition = item.value.precondition ?? ''
  form.status = item.value.status
  form.rowVersion = item.value.rowVersion
  steps.value = item.value.steps.map((step) => ({ action: step.action, expected: step.expected }))
  if (steps.value.length === 0) steps.value = [{ action: '', expected: '' }]
  showEdit.value = true
}

async function save() {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/cases/{case}', {
        params: { path: { project: project.value, case: code.value } },
        body: {
          title: form.title,
          requirement: form.requirement,
          kind: form.kind,
          priority: Number(form.priority),
          precondition: form.precondition,
          status: form.status,
          rowVersion: form.rowVersion,
          steps: steps.value,
        },
      }),
    )
    showEdit.value = false
    succeeded(translate('actions.saved'))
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
    :missing-to="`/projects/${project}/cases`"
    :missing-label="t('case.missingBack')"
    @retry="refetch()"
  >
    <DetailPage
      v-if="item"
      :crumbs="[{ label: t('nav.cases'), to: `/projects/${project}/cases` }, { label: item.code }]"
    >
      <template #title>
        <h1 class="text-xl font-semibold">{{ item.code }} {{ item.title }}</h1>
        <RetestBadges class="mt-2" :project="project" :retest="item.retest" />
        <p
          v-if="item.retest?.change || item.retest?.regression?.length"
          class="mt-1 text-xs text-muted"
        >
          {{ t('cases.advice') }}
        </p>
      </template>
      <template #actions>
        <Button v-if="canEdit" @click="openEdit">{{ t('case.edit') }}</Button>
      </template>
      <template #aside>
        <dl class="space-y-3 py-3 text-sm">
          <div>
            <dt class="text-muted">{{ t('case.requirement') }}</dt>
            <dd>
              <RouterLink
                v-if="item.requirement"
                class="underline"
                :to="`/projects/${project}/requirements/${item.requirement}`"
                >{{ item.requirement }}</RouterLink
              >
              <span v-else>{{ t('case.none') }}</span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('case.kind') }}</dt>
            <dd>{{ t(`case.kindValue.${item.kind}`) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('case.priority') }}</dt>
            <dd>{{ item.priority }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('case.status') }}</dt>
            <dd>{{ t(`case.statusValue.${item.status}`) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('case.latest') }}</dt>
            <dd>
              <span class="pill" :data-tone="item.latestResult || 'pending'">{{
                resultLabel(item.latestResult)
              }}</span>
            </dd>
          </div>
        </dl>
      </template>
      <section class="space-y-2">
        <h2 class="text-base font-semibold">{{ t('case.precondition') }}</h2>
        <p class="whitespace-pre-wrap text-sm">{{ item.precondition || t('case.none') }}</p>
      </section>
      <section class="mt-6">
        <h2 class="text-base font-semibold">{{ t('case.steps') }}</h2>
        <table class="mt-2 w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2">{{ t('case.index') }}</th>
              <th class="p-2">{{ t('case.action') }}</th>
              <th class="p-2">{{ t('case.expected') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(step, index) in item.steps" :key="index" class="border-b">
              <td class="p-2">{{ index + 1 }}</td>
              <td class="p-2 whitespace-pre-wrap">{{ step.action }}</td>
              <td class="p-2 whitespace-pre-wrap">{{ step.expected }}</td>
            </tr>
          </tbody>
        </table>
      </section>
      <section class="mt-6">
        <h2 class="text-base font-semibold">{{ t('case.executions') }}</h2>
        <p v-if="item.executions.length === 0" class="mt-2 text-sm text-muted">
          {{ t('case.none') }}
        </p>
        <ul v-else class="mt-2 space-y-3 text-sm">
          <li
            v-for="run in item.executions"
            :key="run.run"
            class="rounded-lg border border-line p-3"
          >
            <p>
              <RouterLink class="text-primary" :to="`/projects/${project}/test-runs/${run.run}`">{{
                run.run
              }}</RouterLink>
              · <span class="pill" :data-tone="run.result">{{ resultLabel(run.result) }}</span>
              <span v-if="run.executorName">
                ·
                <ActorName
                  :name="run.executorName"
                  :kind="run.executorKind"
                  :owner="run.executorOwner"
                />
              </span>
              <span v-if="run.executedAt">
                · {{ showWhen(run.executedAt, new Date(), t('time.yesterday')) }}</span
              >
            </p>
            <p v-if="run.actual" class="mt-1 whitespace-pre-wrap">
              {{ t('case.actual') }}：{{ run.actual }}
            </p>
            <p v-if="run.bug">
              <RouterLink class="underline" :to="`/projects/${project}/bugs/${run.bug}`">{{
                run.bug
              }}</RouterLink>
            </p>
          </li>
        </ul>
      </section>
      <section class="mt-6">
        <h2 class="text-base font-semibold">{{ t('case.bugs') }}</h2>
        <p v-if="item.bugs.length === 0" class="mt-2 text-sm text-muted">{{ t('case.noBugs') }}</p>
        <ul v-else class="mt-2 text-sm">
          <li v-for="bug in item.bugs" :key="bug">
            <RouterLink class="underline" :to="`/projects/${project}/bugs/${bug}`">{{
              bug
            }}</RouterLink>
          </li>
        </ul>
      </section>
    </DetailPage>
  </AsyncState>

  <Sheet :open="showEdit" :title="t('case.edit')" @close="showEdit = false">
    <form id="edit-case" class="grid gap-4" @submit.prevent="save">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <Label for="case-title">{{ t('nav.cases') }}</Label>
      <Input id="case-title" v-model="form.title" required data-testid="case-title" />
      <Label for="case-requirement">{{ t('case.requirement') }}</Label>
      <Select id="case-requirement" v-model="form.requirement" required>
        <option v-for="req in requirements?.items ?? []" :key="req.id" :value="req.code">
          {{ req.code }} {{ req.name }}
        </option>
      </Select>
      <Label for="case-kind">{{ t('case.kind') }}</Label>
      <Select id="case-kind" v-model="form.kind">
        <option v-for="kind in kinds" :key="kind" :value="kind">
          {{ t(`case.kindValue.${kind}`) }}
        </option>
      </Select>
      <Label for="case-priority">{{ t('case.priority') }}</Label>
      <Select id="case-priority" v-model="form.priority">
        <option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
          {{ level }}
        </option>
      </Select>
      <Label for="case-status">{{ t('case.status') }}</Label>
      <Select id="case-status" v-model="form.status">
        <option value="active">{{ t('case.statusValue.active') }}</option>
        <option value="obsolete">{{ t('case.statusValue.obsolete') }}</option>
      </Select>
      <Label for="case-precondition">{{ t('case.precondition') }}</Label>
      <Textarea id="case-precondition" v-model="form.precondition" />
      <div v-for="(step, index) in steps" :key="index" class="grid gap-2">
        <Label :for="`step-action-${index}`">{{ t('case.action') }} {{ index + 1 }}</Label>
        <Input :id="`step-action-${index}`" v-model="step.action" />
        <Label :for="`step-expected-${index}`">{{ t('case.expected') }} {{ index + 1 }}</Label>
        <Input :id="`step-expected-${index}`" v-model="step.expected" />
        <Button
          v-if="steps.length > 1"
          type="button"
          variant="ghost"
          @click="steps.splice(index, 1)"
          >{{ t('case.removeStep') }}</Button
        >
      </div>
      <Button type="button" variant="ghost" @click="steps.push({ action: '', expected: '' })">{{
        t('case.addStep')
      }}</Button>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showEdit = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-case" data-testid="case-save">{{
        t('actions.save')
      }}</Button>
    </template>
  </Sheet>
</template>
