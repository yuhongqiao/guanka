<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Checkbox from '@/components/ui/checkbox.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { downloadRepoTemplate } from '@/lib/template-download'

const route = useRoute()
const client = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = computed(() => String(route.params.project))

const {
  data: view,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'onboarding']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/onboarding', { params: { path: { project: code.value } } }),
    ),
})

const selected = ref<string[]>([])
const dates = ref<Record<string, string>>({})
const notes = ref<Record<string, string>>({})
const formError = ref('')
const sheetOpen = ref(false)
const confirmBackfill = ref(false)
const confirmFinish = ref(false)
const saving = ref(false)
const error = ref<unknown>(null)
const copied = ref(false)

function phaseKey(requirement: string, phase: string) {
  return `${requirement}:${phase}`
}

function allows(action: string) {
  return (view.value?.allowedActions ?? []).includes(action)
}

function canPick(version: string, status: string) {
  return (
    allows('backfill') && version !== '' && (status === 'not_started' || status === 'in_progress')
  )
}

const picked = computed(() => {
  const rows = view.value?.requirements ?? []
  return selected.value.flatMap((key) => {
    const [requirement, phase] = key.split(':')
    if (!requirement || !phase) return []
    const req = rows.find((item) => item.code === requirement)
    const row = req?.phases.find((item) => item.phase === phase)
    if (!req || !row || !canPick(req.version, row.status)) return []
    return [{ key, requirement, phase, rowVersion: row.rowVersion, name: req.name }]
  })
})

const instructions = computed(() => {
  const base = view.value?.publicUrl ?? ''
  return translate('onboarding.instructions', {
    url: base,
    board: `${base}/projects/${code.value}`,
    mcp: `${base}/mcp`,
  })
})

const repoText = computed(() => {
  const row = view.value
  if (!row?.repoBound) return translate('onboarding.repoNone')
  if (!row.lastSyncAt) return translate('onboarding.repoBound')
  const when = showWhen(row.lastSyncAt, new Date(), translate('time.yesterday'))
  return row.lastSyncOk
    ? `${translate('onboarding.repoOk')} ${when}`
    : `${translate('onboarding.repoFail')} ${when}`
})

function toggle(requirement: string, phase: string, on: boolean) {
  const key = phaseKey(requirement, phase)
  selected.value = on ? [...selected.value, key] : selected.value.filter((item) => item !== key)
}

function openSheet() {
  error.value = null
  for (const item of picked.value) {
    dates.value[item.key] ??= ''
    notes.value[item.key] ??= ''
  }
  sheetOpen.value = true
}

function askBackfill() {
  const missing = picked.value.some(
    (item) => !dates.value[item.key] || !notes.value[item.key]?.trim(),
  )
  if (missing) {
    formError.value = translate('onboarding.needBoth')
    return
  }
  formError.value = ''
  confirmBackfill.value = true
}

async function sendBackfill() {
  confirmBackfill.value = false
  error.value = null
  saving.value = true
  try {
    await call(
      api.POST('/api/projects/{project}/onboarding/backfill', {
        params: { path: { project: code.value } },
        body: {
          items: picked.value.map((item) => ({
            requirement: item.requirement,
            phase: item.phase,
            passedOn: dates.value[item.key] ?? '',
            evidence: notes.value[item.key]?.trim() ?? '',
            rowVersion: item.rowVersion,
          })),
        },
      }),
    )
    selected.value = []
    sheetOpen.value = false
    succeeded(translate('onboarding.recorded'))
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function sendFinish() {
  confirmFinish.value = false
  error.value = null
  saving.value = true
  try {
    await call(
      api.POST('/api/projects/{project}/onboarding/finish', {
        params: { path: { project: code.value } },
      }),
    )
    succeeded(translate('onboarding.finished'))
    await invalidateProject(code.value)
    await client.invalidateQueries({ queryKey: ['projects'] })
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}

async function copyInstructions() {
  await navigator.clipboard.writeText(instructions.value)
  copied.value = true
}

async function download() {
  error.value = null
  try {
    await downloadRepoTemplate(code.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState :pending="isPending" :error="loadError" :empty="false" @retry="refetch()">
    <WorkbenchPage v-if="view" :title="t('onboarding.title')">
      <template #actions>
        <Button
          v-if="allows('finish')"
          variant="ghost"
          data-testid="finish"
          @click="confirmFinish = true"
        >
          {{ t('onboarding.finish') }}
        </Button>
      </template>
      <template #metrics>
        <div class="metric">
          <span class="metric-label">{{ t('onboarding.repo') }}</span>
          <span class="metric-value text-base">{{ repoText }}</span>
        </div>
        <div class="metric">
          <span class="metric-label">{{ t('onboarding.imported') }}</span>
          <span class="metric-value">{{ view.importedRequirements }}</span>
        </div>
        <div class="metric">
          <span class="metric-label">{{ t('onboarding.backfilled') }}</span>
          <span class="metric-value">{{ view.backfilledPhases }}</span>
        </div>
        <div class="metric">
          <span class="metric-label">{{ t('onboarding.dependencies') }}</span>
          <span class="metric-value">{{ view.dependencies }}</span>
        </div>
      </template>

      <section class="space-y-3">
        <h2 class="text-sm font-medium text-ink">{{ t('onboarding.instructionsTitle') }}</h2>
        <Textarea
          :aria-label="t('onboarding.instructionsTitle')"
          data-testid="instructions"
          :model-value="instructions"
          readonly
          rows="12"
        />
        <Button type="button" variant="ghost" @click="copyInstructions">
          {{ copied ? t('onboarding.copied') : t('onboarding.copy') }}
        </Button>
        <p v-if="view.requirements.length === 0" class="text-sm text-muted">
          {{ t('onboarding.noneYet') }}
        </p>
        <article
          v-for="req in view.requirements"
          :key="req.code"
          class="rounded-lg border border-line bg-white p-4"
        >
          <h3 class="text-sm font-medium">{{ req.code }} {{ req.name }}</h3>
          <p v-if="!req.version" class="mt-1 text-xs text-muted">{{ t('onboarding.pool') }}</p>
          <ul class="mt-3 grid gap-2 sm:grid-cols-2">
            <li v-for="phase in req.phases" :key="phase.phase">
              <label
                class="flex items-start gap-2 text-sm"
                :data-testid="`phase-${req.code}-${phase.phase}`"
              >
                <Checkbox
                  v-if="phase.status === 'not_started' || phase.status === 'in_progress'"
                  :checked="selected.includes(phaseKey(req.code, phase.phase))"
                  :disabled="!canPick(req.version, phase.status)"
                  @change="
                    toggle(req.code, phase.phase, ($event.target as HTMLInputElement).checked)
                  "
                />
                <span>
                  {{ t(`phase.${phase.phase}`) }}
                  {{ t(`status.${phase.status}`) }}
                  <span v-if="phase.passedOn">{{ phase.passedOn }}</span>
                </span>
              </label>
            </li>
          </ul>
        </article>
        <Button
          v-if="allows('backfill')"
          data-testid="backfill-open"
          :disabled="picked.length === 0"
          @click="openSheet"
        >
          {{ t('onboarding.backfill') }}
        </Button>
        <Alert v-if="formError">{{ formError }}</Alert>
        <Alert v-else-if="error">{{ plainError(translate, error) }}</Alert>
      </section>

      <template #aside>
        <div class="rounded-lg border border-line bg-white p-4">
          <Button
            v-if="allows('download')"
            type="button"
            variant="ghost"
            data-testid="template-download"
            @click="download"
          >
            {{ t('onboarding.download') }}
          </Button>
        </div>
      </template>
    </WorkbenchPage>
  </AsyncState>

  <Sheet :open="sheetOpen" :title="t('onboarding.backfillTitle')" @close="sheetOpen = false">
    <form id="backfill-form" class="grid gap-4" @submit.prevent="askBackfill">
      <div v-for="item in picked" :key="item.key" class="grid gap-2">
        <p class="text-sm font-medium">{{ item.requirement }} · {{ t(`phase.${item.phase}`) }}</p>
        <Label :for="`backfill-date-${item.requirement}-${item.phase}`">{{
          t('onboarding.passedOn')
        }}</Label>
        <Input
          :id="`backfill-date-${item.requirement}-${item.phase}`"
          v-model="dates[item.key]"
          type="date"
          :data-testid="`backfill-date-${item.requirement}-${item.phase}`"
          required
        />
        <Label :for="`backfill-evidence-${item.requirement}-${item.phase}`">{{
          t('onboarding.evidence')
        }}</Label>
        <Textarea
          :id="`backfill-evidence-${item.requirement}-${item.phase}`"
          v-model="notes[item.key]"
          rows="3"
          :data-testid="`backfill-evidence-${item.requirement}-${item.phase}`"
          required
        />
      </div>
      <Alert v-if="formError">{{ formError }}</Alert>
      <Alert v-else-if="error">{{ plainError(translate, error) }}</Alert>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="sheetOpen = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="button" data-testid="backfill-submit" :disabled="saving" @click="askBackfill">
        {{ t('onboarding.confirmBackfill') }}
      </Button>
    </template>
  </Sheet>

  <Dialog
    :open="confirmBackfill"
    :title="t('onboarding.confirmBackfill')"
    @close="confirmBackfill = false"
  >
    <p>{{ t('onboarding.confirmBackfillBody') }}</p>
    <template #footer>
      <Button variant="ghost" type="button" @click="confirmBackfill = false">{{
        t('actions.cancel')
      }}</Button>
      <Button data-testid="backfill-confirm" :disabled="saving" @click="sendBackfill">
        {{ t('onboarding.confirmBackfill') }}
      </Button>
    </template>
  </Dialog>

  <Dialog
    :open="confirmFinish"
    :title="t('onboarding.confirmFinish')"
    @close="confirmFinish = false"
  >
    <p>{{ t('onboarding.confirmFinishBody') }}</p>
    <template #footer>
      <Button variant="ghost" type="button" @click="confirmFinish = false">{{
        t('actions.cancel')
      }}</Button>
      <Button data-testid="finish-confirm" :disabled="saving" @click="sendFinish">
        {{ t('onboarding.confirmFinish') }}
      </Button>
    </template>
  </Dialog>
</template>
