<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import HandoffFields from './HandoffFields.vue'
import TeamFields from './TeamFields.vue'
import { initialTeam, labels, slots, type Member, type Team } from './team'

type Requirement = components['schemas']['Requirement']
type Action = components['schemas']['HandoffInput']['action']
const props = defineProps<{
  project: string
  items: Requirement[]
  people: Member[]
  batch?: boolean
  detail?: boolean
  expanded?: boolean
}>()
const emit = defineEmits<{ saved: []; returned: [name: string] }>()
const { t } = useI18n()
const client = useQueryClient()
const current = computed(() => (props.batch ? undefined : props.items[0]))
const snapshot = shallowRef<Requirement[]>([])
const action = ref<Action>()
const busy = ref(false)
const team = ref<Team>({})
const note = ref('')
const environment = ref('')
const error = ref<unknown>()
const actions = computed(() => {
  const options: Action[] = props.batch
    ? ['assign', 'submit']
    : ['submit', 'start', 'pass', 'accept', 'return', 'assign']
  return props.items.length
    ? options.filter((a) => props.items.every((r) => r.handoffActions?.includes(a)))
    : []
})
const members = computed(() => {
  const row = current.value
  if (!row) return ''
  const member = (slot: keyof Team) => {
    const id = row[slot]
    if (!id) return ''
    const name = props.people.find((m) => m.userId === id)?.name ?? t('requirement.unassigned')
    return t(labels[slot]) + ' ' + name
  }
  if (!props.detail && !props.expanded && row.handoff) {
    if (row.handoff === 'returned') return member('developerId')
    if (row.handoff === 'verified' || row.handoff === 'accepted') return member('productId')
    return member('testerId')
  }
  return slots.map(member).filter(Boolean).join(' · ')
})
function label(a: Action) {
  return a === 'submit' && current.value?.handoff === 'returned'
    ? t('requirements.resubmit')
    : t(`requirements.handoffAction.${a}`)
}
const destination = computed(() => {
  const row = snapshot.value[0]
  if (action.value === 'return' && !row?.developerId) return 'developerId'
  if (action.value === 'pass' && !row?.productId) return 'productId'
  return undefined
})
const problem = computed(() => {
  const rows = snapshot.value
  if (rows.length > 50) return t('requirements.handoffLimit')
  if (action.value === 'submit' && !(team.value.testerId ?? rows.every((r) => r.testerId)))
    return t('requirements.needTester')
  if (action.value === 'assign' && team.value.testerId === '' && rows.some((r) => r.handoff))
    return t('requirements.needTester')
  const required = destination.value
  if (
    (required === 'developerId' ||
      (action.value === 'assign' && rows.some((r) => r.handoff === 'returned'))) &&
    team.value.developerId === ''
  )
    return t('requirements.needDeveloper')
  if (
    (required === 'productId' ||
      (action.value === 'assign' && rows.some((r) => r.handoff === 'verified'))) &&
    team.value.productId === ''
  )
    return t('requirements.needProduct')
  return ''
})
function open(a: Action) {
  snapshot.value = props.items
  action.value = a
  note.value = ''
  environment.value = current.value?.testEnvironment ?? ''
  team.value = current.value
    ? initialTeam(
        current.value,
        props.people,
        client.getQueryData<{ id: string }>(['me'])?.id,
        a === 'submit',
      )
    : {}
  error.value = undefined
  if (a === 'start') void save()
}
async function save() {
  if (!action.value || busy.value || problem.value) return
  const items = snapshot.value.map(({ code, rowVersion }) => ({ code, rowVersion }))
  const { project } = props
  busy.value = true
  error.value = undefined
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/handoff', {
        params: { path: { project } },
        body: {
          items,
          action: action.value,
          team: destination.value
            ? { [destination.value]: team.value[destination.value] }
            : ['assign', 'submit'].includes(action.value)
              ? team.value
              : undefined,
          note: note.value.trim(),
          environment:
            action.value === 'submit' && (!props.batch || environment.value.trim())
              ? environment.value.trim()
              : undefined,
        },
      }),
    )
    if (action.value === 'return') {
      const id = destination.value ? team.value.developerId : snapshot.value[0]?.developerId
      const member = props.people.find((m) => id && m.userId === id)
      if (member) emit('returned', member.name)
    }
    action.value = undefined
    succeeded(t('requirements.handoffDone', { count: items.length }))
    emit('saved')
    await Promise.all([
      client.invalidateQueries({ queryKey: ['projects', project] }),
      client.invalidateQueries({ queryKey: ['my'] }),
    ])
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
  <div
    v-if="actions.length || members || current?.handoff"
    class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs"
    :class="
      detail ? 'mb-4 rounded-md border border-line bg-canvas p-3 text-sm' : batch ? '' : 'mt-1'
    "
  >
    <span
      v-if="current?.handoff"
      class="rounded px-2 py-1 font-medium"
      :class="
        current.handoff === 'returned'
          ? 'bg-white text-danger'
          : current.handoff === 'accepted'
            ? 'text-success'
            : 'bg-primary-soft text-primary'
      "
      >{{ t(`requirements.handoffStatus.${current.handoff}`) }}</span
    >
    <span v-if="members" class="text-muted [overflow-wrap:anywhere]">{{ members }}</span>
    <button
      v-for="a in actions"
      :key="a"
      type="button"
      :data-testid="'handoff-' + a"
      :disabled="busy || !people.length"
      class="rounded px-1.5 py-1 font-medium whitespace-nowrap hover:underline disabled:opacity-50"
      :class="
        a === 'return' ? 'text-danger' : a === 'assign' ? 'text-primary' : 'bg-primary text-white'
      "
      @click="open(a)"
    >
      {{ label(a) }}
    </button>
    <p v-if="current?.testEnvironment && detail" class="w-full text-muted [overflow-wrap:anywhere]">
      {{ t('requirements.environment') }} · {{ current.testEnvironment }}
    </p>
    <p
      v-if="current?.handoffNote && (detail || (!expanded && current.handoff === 'returned'))"
      class="w-full whitespace-pre-wrap [overflow-wrap:anywhere]"
      :class="!detail ? 'line-clamp-1' : ''"
      :title="current.handoffNote"
    >
      {{ current.handoffNote }}
    </p>
    <p v-if="detail && current?.handoff" class="w-full text-xs text-muted">
      {{ t('requirements.handoffHint') }}
    </p>
    <Alert v-if="action === 'start' && error">{{ plainError(t, error) }}</Alert>
  </div>
  <Teleport v-if="action && action !== 'start'" to="body">
    <Dialog open :title="label(action)" @close="!busy && (action = undefined)">
      <div class="space-y-3 text-sm">
        <p class="font-medium [overflow-wrap:anywhere]">
          {{
            batch
              ? t('nav.selected', { count: snapshot.length })
              : snapshot[0]?.code + ' · ' + snapshot[0]?.name
          }}
        </p>
        <TeamFields v-if="destination" v-model="team" :people="people" :only="destination" />
        <HandoffFields
          v-model:team="team"
          v-model:note="note"
          v-model:environment="environment"
          :people="people"
          :action="action"
          :batch="batch"
        />
        <p v-if="action === 'pass' || action === 'accept'" class="text-muted">
          {{ t('requirements.handoffHint') }}
        </p>
        <Alert v-if="problem">{{ problem }}</Alert>
        <Alert v-if="error">{{ plainError(t, error) }}</Alert>
      </div>
      <template #footer>
        <Button variant="ghost" :disabled="busy" @click="action = undefined">{{
          t('actions.cancel')
        }}</Button>
        <Button
          :disabled="
            !!problem ||
            (action === 'return' && !note.trim()) ||
            (action === 'assign' && batch && !Object.values(team).some((v) => v !== undefined))
          "
          :pending="busy"
          @click="save"
          >{{ label(action) }}</Button
        >
      </template>
    </Dialog>
  </Teleport>
</template>
