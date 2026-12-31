<script setup lang="ts">
import TeamFields from '@/pages/requirements/TeamFields.vue'
import type { Team } from '@/pages/requirements/team'
import RequirementSchedule from './RequirementSchedule.vue'
import RequirementWriting from './RequirementWriting.vue'
import RequirementFormat from '@/components/RequirementFormat.vue'
import { prototypeURL, writePrototype } from '@/lib/prototype'
import { ChevronRight } from '@lucide/vue'
import RequirementFields from './RequirementFields.vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, watch, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import RequirementPicker from '@/pages/bugs/RequirementPicker.vue'
import IntakeSheet from '@/components/IntakeSheet.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { acceptanceLines } from '@/lib/acceptance'
import { fieldMessage } from '@/lib/errors'

const props = defineProps<{
  project: string
  versions?: components['schemas']['Version'][]
  initialVersion?: string
  unscheduled?: boolean
  initialModule?: string
  manager: boolean
  mode?: string
}>()
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ registered: [code: string] }>()
const { t } = useI18n()
const {
  data: members,
  error: membersError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', props.project, 'members']),
  enabled: open,
  staleTime: 30000,
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: props.project } } }),
    ),
})
const humans = computed(() =>
  (members.value?.items ?? []).filter((m) => m.kind === 'human' && m.status === 'active'),
)
const versions = computed(() => (props.versions ?? []).filter((v) => v.status !== 'closed'))
function defaultVersion() {
  if (props.unscheduled) return null
  if (props.initialVersion)
    return versions.value.find((v) => v.code === props.initialVersion)?.code ?? null
  const [only] = versions.value
  return versions.value.length === 1 && only && !only.requirementPassed ? only.code : null
}
const client = useQueryClient()
const team = ref<Team>({})
watch(
  [humans, team],
  ([people, current]) => {
    if (current.productId !== undefined) return
    const me = client.getQueryData<{ id: string }>(['me'])?.id
    if (me && people.some((m) => m.userId === me && (m.role === 'manager' || m.role === 'product')))
      team.value = { ...current, productId: me }
  },
  { immediate: true },
)
const myName = () => client.getQueryData<{ name: string }>(['me'])?.name ?? ''
const change = computed(() => props.mode === 'change')
const improvement = computed(() => props.mode === 'improvement')
const title = computed(() =>
  change.value
    ? t('requirement.addChange')
    : improvement.value
      ? t('requirements.improve')
      : t('board.register'),
)
const blank = {
  related: '',
  name: '',
  body: '',
  prototype: false,
  link: '',
  acceptance: '',
  docPath: '',
  points: '',
  dueOn: '',
  priority: 'medium',
  append: false,
  reason: '',
}
const form = reactive({
  ...blank,
  version: null as string | null,
  source: 'internal',
  raisedBy: undefined as string | undefined,
  ownerId: '',
  moduleId: '',
})
const requester = computed({
  get: () => form.raisedBy ?? (form.source === 'internal' ? myName() : ''),
  set: (value: string) => {
    form.raisedBy = value
  },
})
const affected = ref<string[]>([])
function reset(keepContext: boolean) {
  if (!keepContext) team.value = {}
  affected.value = []
  Object.assign(form, blank)
  if (!keepContext)
    Object.assign(form, {
      version: defaultVersion(),
      source: 'internal',
      raisedBy: undefined,
      moduleId: props.initialModule ?? '',
      ownerId: '',
    })
}
watch(
  () => form.version,
  () => {
    form.append = false
    form.reason = ''
  },
)
watch(
  () => props.versions,
  (items, previous) => {
    if (open.value && !previous && items && form.version === null) form.version = defaultVersion()
  },
)
const version = computed(() => versions.value.find((v) => v.code === form.version))
const passed = computed(() => version.value?.requirementPassed)
const ready = computed(() => {
  if (form.prototype && !prototypeURL(form.link)) return false
  if (change.value && (!form.related || !affected.value.length)) return false
  if (!form.name.trim() || (form.version !== null && !version.value)) return false
  return !passed.value || (props.manager && form.append && !!form.reason.trim())
})
const criteria = computed(() => acceptanceLines(form.acceptance).length)
function insertStory(markEdited: () => void) {
  form.body = t('requirements.story')
  markEdited()
  document.getElementById('req-body')?.focus()
}

function register() {
  return call(
    api.POST('/api/projects/{project}/requirements', {
      params: { path: { project: props.project } },
      body: {
        name: improvement.value
          ? t('requirements.improvementTitle', { name: form.name.trim() })
          : form.name.trim(),
        ...(change.value
          ? { related: form.related, relation: 'change', affectedDocs: affected.value }
          : {}),
        priority: form.priority,
        ...(form.version === null ? { pool: true } : { version: form.version }),
        ...(passed.value ? { join: 'change', reason: form.reason.trim() } : {}),
        body:
          (form.prototype
            ? writePrototype(form.link, form.body, t('requirements.prototypeLabel'))
            : form.body) || undefined,
        acceptance: form.acceptance || undefined,
        docPath: form.docPath.trim() || undefined,
        ownerId: form.ownerId || undefined,
        team: Object.keys(team.value).length ? team.value : undefined,
        source: form.source,
        raisedBy: form.raisedBy?.trim(),
        moduleId: form.moduleId || undefined,
        dueOn: form.dueOn || undefined,
        storyPoints: form.points === '' ? undefined : Number(form.points),
      },
    }),
  )
}
</script>

<template>
  <IntakeSheet
    v-model="open"
    :project="project"
    kind="requirement"
    :title="title"
    :ready="ready"
    :body="form.body"
    :create="register"
    @registered="emit('registered', $event)"
    @reset="reset"
  >
    <template #default="{ markEdited, images, busy }">
      <div class="space-y-1">
        <Label for="req-name"
          >{{ t('board.name') }} <span class="text-danger" aria-hidden="true">*</span></Label
        >
        <Input
          id="req-name"
          v-model="form.name"
          aria-required="true"
          :placeholder="t('requirements.nameHint')"
        />
      </div>
      <div v-if="change" class="space-y-2 rounded-md bg-canvas p-3 text-sm">
        <Label for="req-origin">{{ t('requirements.origin') }}</Label>
        <RequirementPicker
          id="req-origin"
          v-model="form.related"
          :label="t('requirements.origin')"
          :placeholder="t('scope.choose')"
          :project="project"
          @update:model-value="markEdited"
        />
        <fieldset class="flex flex-wrap gap-x-3 gap-y-1">
          <legend class="mb-1">{{ t('requirement.affected') }}</legend>
          <label
            v-for="doc in ['requirements', 'prototype', 'design', 'test_plan', 'none']"
            :key="doc"
            class="inline-flex items-center gap-1"
          >
            <input
              v-model="affected"
              type="checkbox"
              :value="doc"
              @change="
                affected =
                  doc === 'none'
                    ? affected.includes('none')
                      ? ['none']
                      : []
                    : affected.filter((k) => k !== 'none')
              "
            />
            {{ doc === 'none' ? t('requirement.affectedNone') : t(`master-docs.kind.${doc}`) }}
          </label>
        </fieldset>
      </div>
      <div class="space-y-1">
        <div class="flex items-center justify-between">
          <RequirementFormat
            v-model:prototype="form.prototype"
            v-model:link="form.link"
            class="flex-1"
            @edit="markEdited"
          />
          <Label for="req-body" class="sr-only">{{ t('requirement.body') }}</Label>
          <button
            v-if="!form.body && !form.prototype"
            type="button"
            class="text-xs text-primary"
            @click="insertStory(markEdited)"
          >
            {{ t('requirements.useStory') }}
          </button>
        </div>
        <RequirementWriting
          v-model="form.body"
          :images="images"
          :disabled="busy"
          :placeholder="
            form.prototype
              ? t('requirements.prototypeNotes')
              : change
                ? t('requirements.changeHint')
                : improvement
                  ? t('requirements.improvementHint')
                  : t('requirements.bodyHint')
          "
          @update:model-value="markEdited"
        />
      </div>
      <div class="space-y-1">
        <div class="flex items-center justify-between">
          <Label for="req-acceptance">{{ t('requirement.acceptance') }}</Label>
          <span class="text-xs text-muted">{{
            criteria
              ? t('requirements.criteriaCount', { count: criteria })
              : t('requirement.acceptanceHint')
          }}</span>
        </div>
        <Textarea
          id="req-acceptance"
          v-model="form.acceptance"
          rows="5"
          :placeholder="t('requirements.criteriaHint')"
        />
      </div>
    </template>
    <template #properties="{ error }">
      <div class="grid grid-cols-2 gap-3">
        <RequirementSchedule
          id="reg-version"
          v-model="form.version"
          class="col-span-2"
          :versions="versions"
        />
        <div
          v-if="passed"
          data-testid="join-choice"
          class="col-span-2 space-y-2 rounded-md border border-line bg-white p-3 text-sm"
        >
          <p>
            {{
              manager
                ? t('requirements.passed', { version: form.version })
                : t('requirements.quickManager')
            }}
          </p>
          <label v-if="manager" class="flex items-center gap-2">
            <input v-model="form.append" type="checkbox" value="change" />
            {{ t('scope.change') }}
          </label>
          <template v-if="form.append && manager">
            <Label for="join-reason">{{ t('scope.reason') }}</Label>
            <Textarea id="join-reason" v-model="form.reason" rows="2" required />
          </template>
        </div>
        <div class="space-y-1">
          <Label for="req-priority">{{ t('priority.label') }}</Label>
          <Select id="req-priority" v-model="form.priority">
            <option v-for="priority in ['high', 'medium', 'low']" :key="priority" :value="priority">
              {{ t(`priority.${priority}`) }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="req-owner">{{ t('requirement.owner') }}</Label>
          <Select id="req-owner" v-model="form.ownerId">
            <option value="">{{ t('requirement.unassigned') }}</option>
            <option v-for="member in humans" :key="member.id" :value="member.userId">
              {{ member.name }}
            </option>
          </Select>
          <button v-if="membersError" type="button" class="text-xs text-danger" @click="refetch()">
            {{ t('actions.retry') }}
          </button>
        </div>
      </div>
      <details class="space-y-2">
        <summary class="cursor-pointer text-sm font-medium text-primary">
          {{ t('requirements.team') }}
        </summary>
        <TeamFields v-model="team" :people="humans" />
      </details>
      <RequirementFields
        v-model:module-id="form.moduleId"
        v-model:due-on="form.dueOn"
        v-model:source="form.source"
        v-model:raised-by="requester"
        :project="project"
        :humans="humans"
      />
      <details
        :open="!!form.docPath || form.points !== '' || !!fieldMessage(t, error, 'body.docPath')"
        class="group text-sm"
      >
        <summary class="flex cursor-pointer items-center gap-1 text-muted hover:text-primary">
          <ChevronRight :size="16" class="group-open:rotate-90" aria-hidden="true" />{{
            t('requirements.planning')
          }}
        </summary>
        <div class="mt-2 grid grid-cols-3 gap-3">
          <div class="col-span-2 space-y-1">
            <Label for="req-doc">{{ t('requirement.doc') }}</Label>
            <Input id="req-doc" v-model="form.docPath" :placeholder="t('requirements.docHint')" />
            <p v-if="fieldMessage(t, error, 'body.docPath')" class="text-xs text-danger">
              {{ t('requirements.docHint') }}
            </p>
          </div>
          <div class="space-y-1">
            <Label for="req-points">{{ t('requirement.points') }}</Label>
            <Input id="req-points" v-model="form.points" type="number" min="0" step="0.5" />
          </div>
        </div>
      </details>
    </template>
  </IntakeSheet>
</template>
