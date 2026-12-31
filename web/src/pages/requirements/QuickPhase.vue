<script setup lang="ts">
import HandoffFields from './HandoffFields.vue'
import { initialTeam, type Team, type Member } from './team'
import { useQueryClient } from '@tanstack/vue-query'
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, call } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Select from '@/components/ui/select.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type Requirement = components['schemas']['Requirement']
const props = defineProps<{
  project: string
  item: Requirement
  versions?: components['schemas']['Version'][]
  manager: boolean
  people?: Member[]
}>()
const client = useQueryClient()
const { t } = useI18n()
const snapshot = shallowRef<Requirement>()
const team = ref<Team>({})
const note = ref('')
const environment = ref('')
const version = ref('')
const reason = ref('')
const busy = ref(false)
const error = ref<unknown>()
const choices = computed(() => props.versions?.filter((v) => v.status !== 'closed') ?? [])
const action = computed(() =>
  t(
    (snapshot.value ?? props.item).quickTarget === 'testing'
      ? 'requirements.toTest'
      : 'requirements.toDev',
  ),
)
const title = computed(() =>
  t('requirements.quickTitle', { code: props.item.code, action: action.value }),
)
const skipped = computed(() => {
  const row = snapshot.value
  if (!row) return ''
  return row.phases
    .slice(
      0,
      row.phases.findIndex((p) => p.phase === row.quickTarget),
    )
    .filter((p) => p.status !== 'passed' && p.status !== 'skipped')
    .map((p) => t(`phase.${p.phase}`))
    .join(' · ')
})
const problem = computed(() => {
  const row = snapshot.value
  if (!row) return ''
  if (
    row.id !== props.item.id ||
    row.rowVersion !== props.item.rowVersion ||
    row.phases.some((p, i) => p.rowVersion !== props.item.phases[i]?.rowVersion)
  )
    return t('errors.CONFLICT')
  if (row.quickBlocked === 'tasks') return t('requirements.quickTasks')
  if (row.quickBlocked === 'blocked') return t('requirements.quickBlocker')
  if (row.quickBlocked === 'pending_review') return t('requirements.quickReview')
  if (row.version) return ''
  if (!choices.value.length) return t('requirements.quickNoVersion')
  const selected = choices.value.find((v) => v.code === version.value)
  if (version.value && !selected) return t('errors.VERSION_CLOSED')
  if (selected?.requirementPassed && !props.manager) return t('requirements.quickManager')
  return ''
})
function open() {
  snapshot.value = props.item
  if (props.item.quickTarget === 'testing') {
    team.value = initialTeam(
      props.item,
      props.people ?? [],
      client.getQueryData<{ id: string }>(['me'])?.id,
      true,
    )
    environment.value = props.item.testEnvironment ?? ''
    note.value = ''
  }
  version.value = props.item.version || (choices.value.length === 1 ? choices.value[0]!.code : '')
  reason.value = t(
    props.item.quickTarget !== 'testing'
      ? 'requirements.devReason'
      : skipped.value
        ? 'requirements.testReason'
        : 'requirements.handoffAction.submit',
  )
  error.value = null
}
async function submit() {
  const row = snapshot.value
  const target = row?.quickTarget
  if (
    !row ||
    (target !== 'development' && target !== 'testing') ||
    busy.value ||
    problem.value ||
    !version.value ||
    !reason.value.trim()
  )
    return
  const { project } = props
  busy.value = true
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/quick-phase', {
        params: { path: { project, req: row.code } },
        body: {
          target,
          ...(target === 'testing'
            ? { team: team.value, note: note.value.trim(), environment: environment.value.trim() }
            : {}),
          version: version.value,
          reason: reason.value.trim(),
          rowVersion: row.rowVersion,
          phaseVersions: row.phases.map((p) => p.rowVersion),
        },
      }),
    )
    snapshot.value = undefined
    void client.invalidateQueries({ queryKey: ['my'] })
    succeeded(t('requirements.quickDone', { code: row.code, phase: t(`phase.${target}`) }))
    await client.invalidateQueries({ queryKey: ['projects', project] })
  } catch (err) {
    error.value = err
    if (err instanceof ApiError && err.code === 'CONFLICT')
      await client.invalidateQueries({ queryKey: ['projects', project] })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button
    v-if="
      item.quickTarget &&
      (!item.version || item.quickTarget === 'testing' || item.quickTarget !== item.currentPhase)
    "
    type="button"
    data-testid="quick-phase"
    :aria-label="title"
    class="self-center rounded bg-primary-soft px-2 py-1 text-xs font-medium whitespace-nowrap text-primary hover:underline disabled:opacity-50"
    :disabled="
      busy || (!item.version && !versions) || (item.quickTarget === 'testing' && !people?.length)
    "
    @click="open"
  >
    {{ action }}
  </button>
  <Teleport v-if="snapshot" to="body">
    <Dialog open :title="title" @close="!busy && (snapshot = undefined)">
      <div class="space-y-3 text-sm">
        <p class="font-medium [overflow-wrap:anywhere]">{{ snapshot.name }}</p>
        <div class="flex items-center gap-3 rounded-md bg-canvas p-3">
          <span>{{ t(`phase.${snapshot.currentPhase}`) }}</span>
          <span aria-hidden="true">→</span>
          <strong class="text-primary"
            >{{ t(`phase.${snapshot.quickTarget}`) }} · {{ t('status.in_progress') }}</strong
          >
          <span v-if="snapshot.version" class="ml-auto">{{ snapshot.version }}</span>
        </div>
        <label v-if="!snapshot.version && choices.length" class="block">
          {{ t('requirements.quickVersion') }}
          <Select v-model="version" class="mt-1" :disabled="busy">
            <option value="" disabled>{{ t('requirements.chooseVersion') }}</option>
            <option v-for="v in choices" :key="v.id" :value="v.code">{{ v.code }}</option>
          </Select>
        </label>
        <Alert v-if="problem">{{ problem }}</Alert>
        <RouterLink
          v-if="!snapshot.version && !choices.length && manager"
          class="block text-primary hover:underline"
          :to="{ name: 'versions', params: { project } }"
          >{{ t('requirements.manageVersions') }}</RouterLink
        >
        <template v-if="!problem">
          <p v-if="skipped" class="text-muted">
            {{ t('requirements.quickSkip', { phases: skipped }) }}
          </p>
          <label class="block"
            >{{ t('actions.reason') }}
            <Input v-model="reason" class="mt-1" maxlength="500" :disabled="busy" />
          </label>
          <template v-if="snapshot.quickTarget === 'testing'">
            <HandoffFields
              v-model:team="team"
              v-model:note="note"
              v-model:environment="environment"
              action="submit"
              :people="people ?? []"
            />
            <p v-if="!team.testerId" class="text-warning">{{ t('requirements.needTester') }}</p>
          </template>
          <Alert v-if="error">{{ plainError(t, error) }}</Alert>
        </template>
      </div>
      <template #footer>
        <Button variant="ghost" :disabled="busy" @click="snapshot = undefined">{{
          t('actions.cancel')
        }}</Button>
        <Button
          v-if="!problem"
          :disabled="
            !version || !reason.trim() || (snapshot.quickTarget === 'testing' && !team.testerId)
          "
          :pending="busy"
          @click="submit"
          >{{ action }}</Button
        >
      </template>
    </Dialog>
  </Teleport>
</template>
