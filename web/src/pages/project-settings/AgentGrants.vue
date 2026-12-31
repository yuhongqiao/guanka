<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import type { components } from '@/api/schema'
import Button from '@/components/ui/button.vue'
import Alert from '@/components/ui/alert.vue'
import Dialog from '@/components/ui/dialog.vue'
import { errorText } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{
  project: string
  agent: components['schemas']['AIAgent']
  admin: boolean
  manager: boolean
  readonly: boolean
}>()
const { t } = useI18n()
type Grant = keyof components['schemas']['MemberGrants']
const sections = [
  {
    title: 'projectWork',
    keys: [
      'cancelTasks',
      'closeBugs',
      'closeRequirements',
      'importBugs',
      'addDecisions',
      'createBaselines',
      'withdrawReviews',
    ],
  },
  {
    title: 'projectSetup',
    keys: [
      'editProject',
      'manageVersions',
      'manageSprints',
      'manageMilestones',
      'editEnvironments',
      'addMembers',
    ],
  },
  { title: 'people', keys: ['editRoles', 'createUsers', 'editUsers', 'editDepartments'] },
] satisfies { title: string; keys: Grant[] }[]
const danger: Grant[] = [
  'deleteRequirements',
  'deleteBugs',
  'deleteBugModules',
  'deleteAttachments',
  'deletePlanLines',
  'deleteMilestones',
  'removeMembers',
  'deleteDepartments',
  'disableUsers',
]
const options = [...sections.flatMap((group) => group.keys), ...danger]
const adminOnly: Grant[] = [
  'createUsers',
  'editUsers',
  'editDepartments',
  'deleteDepartments',
  'disableUsers',
]
const destructive = ref(false)
const current = computed<Partial<Record<Grant, boolean>>>(() => props.agent.grants ?? {})
const count = computed(() => options.filter((k) => current.value[k]).length)
const inactive = computed(() =>
  options.filter((key) => current.value[key] && props.agent.effectiveGrants?.[key] === false),
)
const summary = computed(() =>
  t('project-settings.grantSummary', {
    configured: count.value,
    effective: count.value - inactive.value.length,
  }),
)
const initial = ref({ ...current.value })
const draft = ref({ ...current.value })
const open = ref(false)
const busy = ref(false)
const message = ref('')
function edit() {
  destructive.value = false
  initial.value = { ...current.value }
  draft.value = { ...current.value }
  message.value = ''
  open.value = true
}
function allowed(key: Grant) {
  if (props.readonly) return false
  if (!initial.value[key] && !['manager', 'developer', 'tester'].includes(props.agent.role))
    return false
  return adminOnly.includes(key) ? props.admin : props.manager
}
const groups = computed(() => {
  if (destructive.value) return [{ title: '', keys: danger, editable: [], checked: 0 }]
  return sections.map((group) => {
    const editable = group.keys.filter(allowed)
    const checked = editable.filter((key) => draft.value[key]).length
    return { ...group, editable, checked }
  })
})
function toggleGroup(keys: Grant[], checked: boolean) {
  for (const key of keys) draft.value[key] = checked
}
const changes = computed(() => {
  const patch: components['schemas']['GrantPatch'] = {}
  for (const key of options) {
    if (allowed(key) && !!draft.value[key] !== !!initial.value[key]) patch[key] = !!draft.value[key]
  }
  return patch
})
const dangerCount = computed(() => danger.filter((k) => draft.value[k]).length)
const changedCount = computed(() => Object.keys(changes.value).length)
const newDeletions = computed(() => danger.filter((k) => changes.value[k] === true).length)
async function save() {
  busy.value = true
  message.value = ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/agents/{agentId}/grants', {
        params: { path: { project: props.project, agentId: props.agent.id } },
        body: changes.value,
      }),
    )
    open.value = false
    await invalidateProject(props.project)
    succeeded(t('actions.saved'))
  } catch (e) {
    message.value = errorText(t, e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="ml-auto flex items-center gap-3">
    <span
      v-if="agent.effectiveGrants"
      class="text-xs tabular-nums"
      :class="
        inactive.length ? 'rounded bg-amber-50 px-2 py-1 font-medium text-amber-900' : 'text-muted'
      "
    >
      {{ summary }}
    </span>
    <Button variant="ghost" @click="edit"
      >{{ t('project-settings.grants') }} · {{ count }}/{{ options.length }}</Button
    >
  </div>
  <Dialog
    :open="open"
    :title="t('project-settings.grantTitle', { name: agent.name })"
    @close="!busy && (open = false)"
  >
    <div class="agent-grants space-y-4 text-sm">
      <div class="sticky top-0 z-10 flex gap-1 rounded-lg bg-canvas p-1">
        <button
          v-for="risk in [false, true]"
          :key="String(risk)"
          type="button"
          :aria-pressed="destructive === risk"
          class="flex-1 rounded-md px-3 py-2 font-medium"
          :class="[
            destructive === risk ? 'bg-white shadow-sm' : 'text-muted',
            risk && (destructive || dangerCount) ? 'text-danger' : '',
          ]"
          @click="destructive = risk"
        >
          {{ t(risk ? 'project-settings.deletions' : 'project-settings.operations') }}
          <span v-if="risk" class="ml-1 tabular-nums">{{ dangerCount }}/{{ danger.length }}</span>
        </button>
      </div>
      <p
        v-if="readonly || (inactive.length && !destructive)"
        class="rounded-md bg-amber-50 px-3 py-2 text-amber-900"
      >
        {{ t(readonly ? 'project-settings.grantsReadonly' : 'project-settings.inactiveHint') }}
      </p>
      <p v-else :class="destructive ? 'rounded-md bg-red-50 px-3 py-2 text-red-800' : 'text-muted'">
        {{ t(destructive ? 'project-settings.dangerHint' : 'project-settings.grantHint') }}
      </p>
      <section v-for="group in groups" :key="group.title">
        <div v-if="group.title" class="mb-2 flex items-center gap-3">
          <h3 class="font-semibold">{{ t(`project-settings.${group.title}`) }}</h3>
          <label
            class="inline-flex cursor-pointer items-center gap-1.5 text-xs font-medium text-primary has-disabled:cursor-not-allowed has-disabled:text-muted"
          >
            <input
              type="checkbox"
              class="size-4"
              :aria-label="
                t('project-settings.selectGroup', { group: t(`project-settings.${group.title}`) })
              "
              :checked="group.checked > 0 && group.checked === group.editable.length"
              :indeterminate="group.checked > 0 && group.checked < group.editable.length"
              :disabled="busy || !group.editable.length"
              @change="toggleGroup(group.editable, ($event.target as HTMLInputElement).checked)"
            />
            {{ t('nav.selectAll') }}
          </label>
        </div>
        <div
          class="grid gap-2"
          :class="
            destructive ? 'grid-cols-2' : group.title === 'people' ? 'grid-cols-4' : 'grid-cols-3'
          "
        >
          <label
            v-for="key in group.keys"
            :key="key"
            class="flex items-start gap-2 rounded-lg border px-3 py-2"
            :class="[
              allowed(key) ? 'cursor-pointer hover:shadow-sm' : 'cursor-not-allowed bg-canvas',
              inactive.includes(key) && draft[key]
                ? 'border-amber-300 bg-amber-50'
                : draft[key]
                  ? destructive
                    ? 'border-red-300 bg-red-50'
                    : 'border-blue-300 bg-primary-soft'
                  : 'border-line',
            ]"
          >
            <input
              v-model="draft[key]"
              :name="key"
              type="checkbox"
              class="mt-1 size-4 shrink-0"
              :class="{ 'danger-grant': destructive }"
              :disabled="busy || !allowed(key)"
            />
            <span
              ><strong class="font-medium">{{ t(`project-settings.${key}`) }}</strong>
              <span
                v-if="inactive.includes(key) && draft[key]"
                class="ml-2 rounded bg-amber-100 px-1 text-xs font-medium text-amber-900"
                >{{ t('project-settings.inactiveGrant') }}</span
              >
              <span
                v-if="adminOnly.includes(key)"
                class="ml-2 rounded border border-line bg-white px-1 text-xs text-muted"
                >{{ t('project-settings.adminOnly') }}</span
              >
              <span class="mt-0.5 block text-xs text-muted">{{
                t(`project-settings.${key}Hint`)
              }}</span>
            </span>
          </label>
        </div>
      </section>
    </div>
    <template #footer>
      <Alert v-if="message" class="mr-auto">{{ message }}</Alert>
      <span v-else class="mr-auto self-center text-sm text-muted" aria-live="polite">
        {{
          !changedCount && agent.effectiveGrants
            ? summary
            : t('project-settings.pendingGrants', { count: changedCount })
        }}
        <strong v-if="newDeletions" class="ml-2 font-medium text-danger">{{
          t('project-settings.newDeletions', { count: newDeletions })
        }}</strong>
      </span>
      <Button variant="ghost" :disabled="busy" @click="open = false">{{
        t(readonly ? 'actions.close' : 'actions.cancel')
      }}</Button>
      <Button v-if="!readonly" :pending="busy" :disabled="!changedCount" @click="save">{{
        t('project-settings.confirmGrants')
      }}</Button>
    </template>
  </Dialog>
</template>

<style scoped>
:global(.dialog-panel:has(.agent-grants)) {
  width: 960px;
}
.agent-grants input.danger-grant {
  accent-color: var(--color-danger);
}
</style>
