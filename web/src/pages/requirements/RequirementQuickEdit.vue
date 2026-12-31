<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useBugModules } from '@/pages/bugs/bug-modules'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Select from '@/components/ui/select.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{
  project: string
  item: components['schemas']['Requirement']
  humans: components['schemas']['Member'][]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const form = ref<HTMLFormElement>()
onMounted(() => form.value?.querySelector('input')?.focus())
const { data: modules } = useBugModules(() => props.project)
const original = props.item
const moduleId = ref(original.moduleId ?? '')
const dueOn = ref(original.dueOn ?? '')
const name = ref(original.name)
const priority = ref(original.priority)
const ownerId = ref(original.ownerId ?? '')
const busy = ref(false)
const error = ref<unknown>()
const stale = computed(
  () =>
    props.item.rowVersion !== original.rowVersion ||
    props.item.name !== original.name ||
    props.item.priority !== original.priority ||
    props.item.ownerId !== original.ownerId,
)
// The overview deliberately omits the body and acceptance criteria.
const changes = computed(() => ({
  ...(moduleId.value !== (original.moduleId ?? '') && { moduleId: moduleId.value }),
  ...(dueOn.value !== (original.dueOn ?? '') && { dueOn: dueOn.value }),
  ...(name.value.trim() !== original.name && { name: name.value.trim() }),
  ...(priority.value !== original.priority && { priority: priority.value }),
  ...(ownerId.value !== (original.ownerId ?? '') && { ownerId: ownerId.value }),
}))
const ready = computed(
  () => !stale.value && !!name.value.trim() && Object.keys(changes.value).length > 0,
)

async function save() {
  if (busy.value || !ready.value) return
  busy.value = true
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: props.project, req: original.code } },
        body: { rowVersion: original.rowVersion, ...changes.value },
      }),
    )
    succeeded(t('actions.saved'))
    emit('saved')
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form
    ref="form"
    data-testid="requirement-quick-edit"
    class="space-y-2 p-2"
    :aria-label="t('requirements.quickEdit', { code: original.code })"
    @submit.prevent="save"
    @keydown.esc="!busy && emit('close')"
  >
    <Alert v-if="stale">{{ t('errors.CONFLICT') }}</Alert>
    <Alert v-else-if="error">{{ plainError(t, error) }}</Alert>
    <fieldset :disabled="busy" class="flex flex-wrap items-center gap-3">
      <label class="flex min-w-60 flex-1 items-center gap-2 whitespace-nowrap">
        {{ t('board.name') }}<Input v-model="name" name="name" required />
      </label>
      <label class="flex items-center gap-2 whitespace-nowrap">
        {{ t('priority.label') }}
        <Select v-model="priority" name="priority">
          <option v-for="level in ['low', 'medium', 'high']" :key="level" :value="level">
            {{ t(`priority.${level}`) }}
          </option>
        </Select>
      </label>
      <label class="flex items-center gap-2 whitespace-nowrap">
        {{ t('requirement.owner') }}
        <Select v-model="ownerId" name="owner" class="max-w-44">
          <option value="">{{ t('requirement.unassigned') }}</option>
          <option v-for="member in humans" :key="member.id" :value="member.userId">
            {{ member.name }}
          </option>
        </Select>
      </label>
      <label class="flex items-center gap-2 whitespace-nowrap">
        {{ t('bugs.module') }}
        <Select v-model="moduleId" name="module" class="max-w-40" :disabled="!modules">
          <option value="">{{ t('bugs.unclassified') }}</option>
          <option v-for="entry in modules?.items" :key="entry.id" :value="entry.id">
            {{ entry.name }}
          </option>
        </Select>
      </label>
      <label class="flex items-center gap-2 whitespace-nowrap">
        {{ t('requirement.dueOn') }}
        <Input v-model="dueOn" name="dueOn" type="date" />
      </label>
      <Button variant="ghost" @click="emit('close')">{{ t('actions.cancel') }}</Button>
      <Button type="submit" :disabled="!ready" :pending="busy">{{ t('actions.save') }}</Button>
    </fieldset>
  </form>
</template>
