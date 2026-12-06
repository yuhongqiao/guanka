<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText, fieldMessage } from '@/lib/errors'

export type ProjectProfile = {
  code: string
  name: string
  status: string
  departmentId: string
  ownerId: string
  ownerName: string
  startsOn: string
  endsOn: string
  summary: string
}

const props = defineProps<{
  profile: ProjectProfile
  departments: { id: string; name: string }[]
  owners: { id: string; name: string }[]
  editable: boolean
  /** When set, the status field and save stay available even if the other fields are locked. */
  statusEditable?: boolean
  error: unknown
  showSave?: boolean
  saving?: boolean
}>()
const emit = defineEmits<{ save: [draft: ProjectProfile] }>()

const { t, te } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const confirming = ref(false)
const openedStatus = ref('active')

const draft = reactive<ProjectProfile>({
  code: '',
  name: '',
  status: 'active',
  departmentId: '',
  ownerId: '',
  ownerName: '',
  startsOn: '',
  endsOn: '',
  summary: '',
})

function snap(value: ProjectProfile) {
  return JSON.stringify({
    code: value.code,
    name: value.name,
    status: value.status || 'active',
    departmentId: value.departmentId,
    ownerId: value.ownerId,
    ownerName: value.ownerName,
    startsOn: value.startsOn,
    endsOn: value.endsOn,
    summary: value.summary,
  })
}

const baseline = ref('')

function take(value: ProjectProfile) {
  draft.code = value.code
  draft.name = value.name
  draft.status = value.status || 'active'
  draft.departmentId = value.departmentId
  draft.ownerId = value.ownerId
  draft.ownerName = value.ownerName
  draft.startsOn = value.startsOn
  draft.endsOn = value.endsOn
  draft.summary = value.summary
  baseline.value = snap(draft)
  openedStatus.value = draft.status
}

watch(
  () => props.profile,
  (value) => {
    const incoming = snap({ ...value, status: value.status || 'active' })
    const current = snap(draft)
    if (baseline.value === '' || current === baseline.value) {
      take(value)
      return
    }
    if (incoming === current) {
      baseline.value = incoming
      openedStatus.value = draft.status
    }
  },
  { immediate: true, deep: true },
)

const ownerOptions = computed(() => {
  const options = props.owners.map((item) => ({ id: item.id, name: item.name }))
  if (draft.ownerId && !options.some((item) => item.id === draft.ownerId)) {
    options.unshift({ id: draft.ownerId, name: draft.ownerName || draft.ownerId })
  }
  return options
})

function projectStatus(value: string) {
  const key = `projects.status_${value}`
  return te(key) ? String(t(key)) : value
}

function statusAction(value: string) {
  return value === 'closed' ? t('projects.closeProject') : t('projects.pauseProject')
}

// An omitted Boolean prop is false, so status stays on whenever the form is editable.
const statusOn = computed(() => props.editable || props.statusEditable === true)

function askSave() {
  if (!statusOn.value) return
  const next = draft.status
  if (next !== openedStatus.value && (next === 'paused' || next === 'closed')) {
    confirming.value = true
    return
  }
  emit('save', { ...draft })
}
</script>

<template>
  <form
    id="project-form"
    class="grid gap-3"
    data-testid="project-profile-form"
    @submit.prevent="askSave"
  >
    <div>
      <Label for="project-code">{{ t('projects.code') }}</Label>
      <p id="project-code" class="mt-1 text-sm">{{ draft.code }}</p>
    </div>
    <div>
      <Label for="project-name">{{ t('projects.name') }}</Label>
      <Input
        id="project-name"
        v-model="draft.name"
        class="mt-1"
        required
        :disabled="!editable"
        :aria-invalid="fieldMessage(translate, error, 'body.name') ? 'true' : undefined"
      />
      <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.name') }}</p>
    </div>
    <div>
      <Label for="project-status">{{ t('projects.status') }}</Label>
      <Select id="project-status" v-model="draft.status" class="mt-1" :disabled="!statusOn">
        <option value="active">{{ t('projects.status_active') }}</option>
        <option value="paused">{{ t('projects.status_paused') }}</option>
        <option value="closed">{{ t('projects.status_closed') }}</option>
      </Select>
    </div>
    <div>
      <Label for="project-department">{{ t('projects.department') }}</Label>
      <Select
        id="project-department"
        v-model="draft.departmentId"
        class="mt-1"
        :disabled="!editable"
      >
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="item in departments" :key="item.id" :value="item.id">{{ item.name }}</option>
      </Select>
    </div>
    <div>
      <Label for="project-owner">{{ t('projects.owner') }}</Label>
      <Select
        id="project-owner"
        v-model="draft.ownerId"
        class="mt-1"
        :disabled="!editable"
        :aria-invalid="fieldMessage(translate, error, 'body.ownerId') ? 'true' : undefined"
      >
        <option v-if="!draft.ownerId" value="">{{ t('states.notSet') }}</option>
        <option v-for="item in ownerOptions" :key="item.id" :value="item.id">
          {{ item.name }}
        </option>
      </Select>
      <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.ownerId') }}</p>
    </div>
    <div>
      <Label for="project-start">{{ t('projects.startsOn') }}</Label>
      <Input
        id="project-start"
        v-model="draft.startsOn"
        type="date"
        class="mt-1"
        :disabled="!editable"
        :aria-invalid="fieldMessage(translate, error, 'body.startsOn') ? 'true' : undefined"
      />
      <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.startsOn') }}</p>
    </div>
    <div>
      <Label for="project-end">{{ t('projects.endsOn') }}</Label>
      <Input
        id="project-end"
        v-model="draft.endsOn"
        type="date"
        class="mt-1"
        :disabled="!editable"
        :aria-invalid="fieldMessage(translate, error, 'body.endsOn') ? 'true' : undefined"
      />
      <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.endsOn') }}</p>
    </div>
    <div>
      <Label for="project-summary">{{ t('projects.summary') }}</Label>
      <Textarea
        id="project-summary"
        v-model="draft.summary"
        class="mt-1"
        rows="3"
        :disabled="!editable"
      />
    </div>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <div v-if="showSave && statusOn" class="flex justify-end">
      <Button type="submit">{{ t('actions.save') }}</Button>
    </div>
  </form>
  <Dialog
    :open="confirming"
    :title="t('projects.confirmStatus', { name: draft.name, status: projectStatus(draft.status) })"
    @close="confirming = false"
  >
    <p>{{ t('projects.confirmStatusBody') }}</p>
    <template #footer>
      <Button variant="ghost" type="button" @click="confirming = false">{{
        t('actions.cancel')
      }}</Button>
      <Button
        :disabled="saving"
        @click="
          () => {
            confirming = false
            emit('save', { ...draft })
          }
        "
        >{{ statusAction(draft.status) }}</Button
      >
    </template>
  </Dialog>
</template>
