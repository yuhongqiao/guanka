<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{
  project: string
  versions: components['schemas']['Version'][]
  items: components['schemas']['Requirement'][]
  pool?: boolean
}>()
const selected = defineModel<string[]>({ required: true })
const { t } = useI18n()
const client = useQueryClient()
const open = ref(false)
const busy = ref(false)
const error = ref<unknown>()
const target = ref('')
const reason = ref('')
const title = computed(() => (props.pool ? t('backlog.plan') : t('requirements.move')))
const choices = computed(() => props.versions.filter((v) => v.status !== 'closed'))
const needsReason = computed(() => {
  const passed = new Set(props.versions.filter((v) => v.requirementPassed).map((v) => v.code))
  return (
    passed.has(target.value) ||
    props.items.some((item) => selected.value.includes(item.code) && passed.has(item.version))
  )
})
const ready = computed(
  () => (!props.pool || target.value) && (!needsReason.value || reason.value.trim()),
)
function start() {
  target.value = props.pool && choices.value.length === 1 ? choices.value[0]!.code : ''
  reason.value = ''
  error.value = null
  open.value = true
}
async function move() {
  if (busy.value || !ready.value) return
  busy.value = true
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/batch-move', {
        params: { path: { project: props.project } },
        body: {
          codes: selected.value,
          version: target.value || undefined,
          reason: needsReason.value ? reason.value.trim() : undefined,
        },
      }),
    )
    open.value = false
    selected.value = []
    succeeded(props.pool ? t('backlog.planned') : t('done.moved'))
    await client.invalidateQueries({
      queryKey: ['projects', props.project],
      predicate: (q) => !['members', 'project', 'reviews', 'bugs'].includes(String(q.queryKey[2])),
    })
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <Button variant="ghost" @click="start">{{ title }}</Button>
  <Dialog :open="open" :title="title" @close="!busy && (open = false)">
    <form id="move-requirements" class="space-y-3" @submit.prevent="move">
      <Alert v-if="error">{{ plainError(t, error) }}</Alert>
      <Label :for="pool ? 'pool-version' : 'move-version'">{{ t('requirements.version') }}</Label>
      <Select :id="pool ? 'pool-version' : 'move-version'" v-model="target" :required="pool">
        <option value="" :disabled="pool">
          {{ pool ? t('backlog.pickVersion') : t('requirements.pool') }}
        </option>
        <option v-for="item in choices" :key="item.id" :value="item.code">{{ item.code }}</option>
      </Select>
      <template v-if="needsReason">
        <Label :for="pool ? 'plan-reason' : 'move-reason'">{{ t('scope.reason') }}</Label>
        <Textarea :id="pool ? 'plan-reason' : 'move-reason'" v-model="reason" rows="2" required />
      </template>
    </form>
    <template #footer>
      <Button variant="ghost" :disabled="busy" @click="open = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="move-requirements" :disabled="!ready" :pending="busy">{{
        title
      }}</Button>
    </template>
  </Dialog>
</template>
