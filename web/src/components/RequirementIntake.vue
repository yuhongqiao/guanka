<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, reactive, watch, ref } from 'vue'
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

const RequirementEditor = defineAsyncComponent(() => import('./RequirementEditor.vue'))
const props = defineProps<{
  project: string
  versions: components['schemas']['Version'][]
  initialVersion?: string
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
const versions = computed(() => props.versions.filter((v) => v.status !== 'closed'))
const fresh = computed(() => versions.value.filter((v) => !v.requirementPassed))
const sources = ['contract', 'meeting', 'chat', 'email', 'verbal', 'other', 'import']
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
  acceptance: '',
  docPath: '',
  points: '',
  priority: 'medium',
  join: '',
  reason: '',
  place: '',
}
const form = reactive({ ...blank, version: '', source: '', raisedBy: '', ownerId: '' })
const affected = ref<string[]>([])
function reset(keepContext: boolean) {
  affected.value = []
  Object.assign(form, blank)
  if (!keepContext)
    Object.assign(form, {
      version: versions.value.find((v) => v.code === props.initialVersion)?.code ?? '',
      source: '',
      raisedBy: '',
      ownerId: '',
    })
}
watch(
  () => form.version,
  () => {
    form.join = ''
    form.reason = ''
    form.place = ''
  },
)
watch(versions, (items, previous) => {
  if (
    open.value &&
    props.initialVersion &&
    !form.version &&
    !previous.length &&
    items.some((v) => v.code === props.initialVersion)
  )
    form.version = props.initialVersion
})
const version = computed(() => versions.value.find((v) => v.code === form.version))
const passed = computed(() => version.value?.requirementPassed)
const ready = computed(() => {
  if (change.value && (!form.related || !affected.value.length)) return false
  if (!form.name.trim() || (form.version && !version.value)) return false
  if (!passed.value) return true
  if (form.join === 'change') return props.manager && !!form.reason.trim()
  return (
    form.join === 'new' && (form.place === 'pool' || fresh.value.some((v) => v.code === form.place))
  )
})
const criteria = computed(() => acceptanceLines(form.acceptance).length)
function insertStory(markEdited: () => void) {
  form.body = t('requirements.story')
  markEdited()
  document.getElementById('req-body')?.focus()
}

function register() {
  const join = passed.value ? form.join : undefined
  const target = join === 'new' ? (form.place === 'pool' ? '' : form.place) : form.version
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
        ...(target ? { version: target } : { pool: true }),
        join,
        reason: join === 'change' ? form.reason.trim() : undefined,
        body: form.body || undefined,
        acceptance: form.acceptance || undefined,
        docPath: form.docPath.trim() || undefined,
        ownerId: form.ownerId || undefined,
        source: form.source || undefined,
        raisedBy: form.raisedBy.trim() || undefined,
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
          <Label for="req-body">{{ t('requirement.body') }}</Label>
          <button
            v-if="!form.body"
            type="button"
            class="text-xs text-primary"
            @click="insertStory(markEdited)"
          >
            {{ t('requirements.useStory') }}
          </button>
        </div>
        <RequirementEditor
          v-model="form.body"
          :images="images"
          :disabled="busy"
          :placeholder="
            change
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
          rows="4"
          :placeholder="t('requirements.criteriaHint')"
        />
      </div>
    </template>
    <template #properties="{ error }">
      <div class="grid grid-cols-2 gap-3">
        <div class="col-span-2 space-y-1">
          <Label for="reg-version">{{ t('requirements.version') }}</Label>
          <Select id="reg-version" v-model="form.version">
            <option value="">{{ t('requirements.pool') }}</option>
            <option v-for="item in versions" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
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
            <option value="">{{ t('states.notSet') }}</option>
            <option v-for="member in humans" :key="member.id" :value="member.userId">
              {{ member.name }}
            </option>
          </Select>
          <button v-if="membersError" type="button" class="text-xs text-danger" @click="refetch()">
            {{ t('actions.retry') }}
          </button>
        </div>
      </div>
      <fieldset
        v-if="passed"
        data-testid="join-choice"
        class="space-y-2 rounded-md bg-canvas p-3 text-sm"
      >
        <legend class="sr-only">{{ t('scope.join') }}</legend>
        <p class="font-medium">{{ t('requirements.passed', { version: form.version }) }}</p>
        <label v-if="manager" class="flex items-center gap-2"
          ><input v-model="form.join" type="radio" name="join-mode" value="change" />{{
            t('scope.change')
          }}</label
        >
        <label class="flex items-center gap-2"
          ><input v-model="form.join" type="radio" name="join-mode" value="new" />{{
            t('scope.fresh')
          }}</label
        >
        <template v-if="form.join === 'change' && manager">
          <Label for="join-reason">{{ t('scope.reason') }}</Label>
          <Textarea id="join-reason" v-model="form.reason" rows="2" required />
        </template>
        <template v-if="form.join === 'new'">
          <Label for="fresh-place">{{ t('scope.place') }}</Label>
          <Select id="fresh-place" v-model="form.place" required>
            <option value="">{{ t('scope.choose') }}</option>
            <option value="pool">{{ t('scope.pool') }}</option>
            <option v-for="v in fresh" :key="v.id" :value="v.code">{{ v.code }}</option>
          </Select>
        </template>
      </fieldset>
      <div class="grid gap-3">
        <div class="space-y-1">
          <Label for="req-source">{{ t('requirement.source') }}</Label>
          <Select id="req-source" v-model="form.source">
            <option value="">{{ t('states.notSet') }}</option>
            <option v-for="source in sources" :key="source" :value="source">
              {{ t(`requirement.source${source[0]?.toUpperCase()}${source.slice(1)}`) }}
            </option>
          </Select>
        </div>
        <div class="space-y-1">
          <Label for="req-raised">{{ t('requirement.raisedBy') }}</Label>
          <Input
            id="req-raised"
            v-model="form.raisedBy"
            :placeholder="t('requirements.raisedHint')"
          />
        </div>
      </div>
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
