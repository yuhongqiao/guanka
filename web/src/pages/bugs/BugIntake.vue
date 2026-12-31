<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import { computed, defineAsyncComponent, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import IntakeSheet from '@/components/IntakeSheet.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import BugModuleSelect from '@/pages/bugs/BugModuleSelect.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { fieldMessage } from '@/lib/errors'
import RequirementPicker from './RequirementPicker.vue'

const RequirementEditor = defineAsyncComponent(() => import('@/components/RequirementEditor.vue'))
const props = defineProps<{
  project: string
  versions: components['schemas']['Version'][]
  people: components['schemas']['Member'][]
  initialModule?: string
  initialVersion?: string
  initialRequirement?: string
  initialDeveloper?: string
}>()
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ created: [id: string] }>()
const { t } = useI18n()
const blank = {
  title: '',
  steps: '',
  expected: '',
  actual: '',
  severity: '3',
  priority: '3',
  kind: 'code',
  task: '',
  assignee: '',
  dueOn: '',
}
const form = reactive({ ...blank, moduleId: '', version: '', requirement: '', environment: '' })
function reset(keepContext: boolean) {
  Object.assign(form, blank)
  if (props.initialDeveloper)
    form.assignee =
      props.people.find((person) => person.userId === props.initialDeveloper)?.id ?? ''
  if (!keepContext)
    Object.assign(form, {
      moduleId: props.initialModule ?? '',
      version: props.initialVersion ?? '',
      requirement: props.initialRequirement ?? '',
      environment: '',
    })
}

// The API and the existing detail editor both use a single Markdown field.
const steps = computed(() => {
  if (!form.expected.trim() && !form.actual.trim() && !form.environment.trim()) return form.steps
  return (['environment', 'steps', 'expected', 'actual'] as const)
    .filter((field) => form[field].trim())
    .map((field) => `**${t(`bugs.${field}`)}**\n\n${form[field].trim()}`)
    .join('\n\n')
})
const tooLong = computed(() => steps.value.length > 20000 && Array.from(steps.value).length > 20000)
function save() {
  const assignee = props.people.find((person) => person.id === form.assignee)
  return call(
    api.POST('/api/projects/{project}/bugs', {
      params: { path: { project: props.project } },
      body: {
        title: form.title.trim(),
        steps: steps.value,
        severity: Number(form.severity),
        priority: Number(form.priority),
        kind: form.kind,
        moduleId: form.moduleId || undefined,
        version: form.version,
        requirement: form.requirement,
        task: form.task.trim(),
        dueOn: form.dueOn,
        userId: assignee?.userId,
        agentId: assignee?.agentId,
      },
    }),
  )
}
</script>

<template>
  <IntakeSheet
    v-model="open"
    :project="project"
    kind="bug"
    :title="t('bugs.create')"
    :ready="!!form.title.trim() && !tooLong"
    :body="steps"
    :create="save"
    @created="emit('created', $event.id)"
    @reset="reset"
  >
    <template #default="{ images, busy, markEdited }">
      <div class="space-y-1">
        <Label for="bug-title"
          >{{ t('bugs.name') }} <span class="text-danger" aria-hidden="true">*</span></Label
        >
        <Input
          id="bug-title"
          v-model="form.title"
          data-testid="bug-title"
          maxlength="200"
          aria-required="true"
          :placeholder="t('bugs.titleHint')"
        />
      </div>
      <div class="space-y-1">
        <Label for="bug-steps">{{ t('bugs.steps') }}</Label>
        <RequirementEditor
          v-model="form.steps"
          field-id="bug-steps"
          :label="t('bugs.steps')"
          :images="images"
          :disabled="busy"
          :placeholder="t('bugs.stepsHint')"
          @update:model-value="markEdited"
        />
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div class="space-y-1">
          <Label for="bug-expected">{{ t('bugs.expected') }}</Label>
          <Textarea
            id="bug-expected"
            v-model="form.expected"
            rows="3"
            :placeholder="t('bugs.expectedHint')"
          />
        </div>
        <div class="space-y-1">
          <Label for="bug-actual">{{ t('bugs.actual') }}</Label>
          <Textarea
            id="bug-actual"
            v-model="form.actual"
            rows="3"
            :placeholder="t('bugs.actualHint')"
          />
        </div>
      </div>
      <div class="space-y-1">
        <Label for="bug-environment">{{ t('bugs.environment') }}</Label>
        <Input id="bug-environment" v-model="form.environment" :placeholder="t('bugs.envHint')" />
      </div>
      <p v-if="tooLong" class="text-xs text-danger" role="alert">{{ t('bugs.tooLong') }}</p>
    </template>
    <template #properties="{ error }">
      <fieldset v-for="key in ['severity', 'priority'] as const" :key="key" class="min-w-0">
        <legend class="mb-1.5 font-medium">
          {{ key === 'severity' ? t('bugs.severity') : t('bugs.priority') }}
        </legend>
        <div :id="'bug-' + key" class="level-options">
          <label
            v-for="level in 4"
            :key="level"
            :data-level="key === 'severity' ? level : undefined"
          >
            <input
              v-model="form[key]"
              type="radio"
              class="sr-only"
              :name="key"
              :value="String(level)"
            />
            <span v-if="key === 'severity'"
              >{{ level }} {{ t(`bugs.severityLevel.${level}`) }}</span
            >
            <span v-else>P{{ level }}</span>
          </label>
        </div>
        <p
          v-if="key === 'severity' && Number(form.severity) <= 2"
          role="status"
          class="mt-2 text-xs text-warning"
        >
          {{ t('bugs.blocksGate') }}
        </p>
      </fieldset>
      <BugModuleSelect v-model="form.moduleId" :project="project" />
      <div class="space-y-1">
        <Label for="bug-assignee">{{ t('bugs.assignee') }}</Label>
        <Select id="bug-assignee" v-model="form.assignee">
          <option value="">{{ t('bugs.none') }}</option>
          <option v-for="member in people" :key="member.id" :value="member.id">
            {{ member.name }}
          </option>
        </Select>
      </div>
      <div class="grid min-w-0 grid-cols-2 gap-3">
        <div class="space-y-1">
          <Label for="bug-kind">{{ t('bugs.kind') }}</Label>
          <Select id="bug-kind" v-model="form.kind">
            <option
              v-for="kind in ['code', 'design', 'config', 'performance', 'security', 'other']"
              :key="kind"
              :value="kind"
            >
              {{ t(`bugs.kindValue.${kind}`) }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="bug-version">{{ t('bugs.version') }}</Label>
          <Select id="bug-version" v-model="form.version">
            <option value="">{{ t('states.notSet') }}</option>
            <option v-for="item in versions" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </div>
      </div>
      <div class="space-y-1">
        <Label for="bug-requirement">{{ t('bugs.requirement') }}</Label>
        <RequirementPicker
          id="bug-requirement"
          v-model="form.requirement"
          :project="project"
          :placeholder="t('states.notSet')"
        />
        <p v-if="fieldMessage(t, error, 'body.requirement')" class="text-xs text-danger">
          {{ t('bugs.noRequirement') }}
        </p>
      </div>
      <details
        class="group text-sm"
        :open="!!form.task || !!form.dueOn || !!fieldMessage(t, error, 'body.task')"
      >
        <summary class="flex cursor-pointer items-center gap-1 text-muted hover:text-primary">
          <ChevronRight :size="16" class="group-open:rotate-90" aria-hidden="true" />{{
            t('bugs.planning')
          }}
        </summary>
        <div class="mt-2 grid gap-3">
          <div class="space-y-1">
            <Label for="bug-task">{{ t('bugs.task') }}</Label>
            <Input id="bug-task" v-model="form.task" placeholder="REQ-001/T1" />
            <p v-if="fieldMessage(t, error, 'body.task')" class="text-xs text-danger">
              {{ t('bugs.taskError') }}
            </p>
          </div>
          <div class="space-y-1">
            <Label for="bug-due">{{ t('bugs.due') }}</Label>
            <Input id="bug-due" v-model="form.dueOn" type="date" />
          </div>
        </div>
      </details>
    </template>
  </IntakeSheet>
</template>
