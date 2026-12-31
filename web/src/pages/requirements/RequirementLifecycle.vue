<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type Action = components['schemas']['RequirementLifecycleChange']['action']
const props = defineProps<{
  project: string
  item: components['schemas']['Requirement']
  versions?: components['schemas']['Version'][]
  returnTo?: string
}>()
const { t } = useI18n()
const client = useQueryClient()
const router = useRouter()
const actions: Action[] = ['close', 'reopen', 'delete', 'restore']
const selected = ref<Action>()
const reason = ref('')
const error = ref<unknown>()
const busy = ref(false)
const needsReason = computed(
  () =>
    (error.value instanceof ApiError && error.value.code === 'REASON_REQUIRED') ||
    ((!props.item.closedAt || selected.value === 'reopen') &&
      (props.item.archivedAfterGate ||
        props.versions?.some((v) => v.code === props.item.version && v.requirementPassed))),
)
function title(action: Action) {
  return t('requirements.lifecycleTitle', {
    action: t(`requirements.${action}`),
    code: props.item.code,
  })
}

function choose(action: Action) {
  selected.value = action
  reason.value = ''
  error.value = null
}

async function submit() {
  const action = selected.value
  if (!action || busy.value) return
  busy.value = true
  error.value = null
  const { project, item, returnTo } = props
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/lifecycle', {
        params: { path: { project, req: item.code } },
        body: {
          action,
          rowVersion: item.rowVersion,
          confirm: action === 'delete',
          reason: reason.value.trim() || undefined,
        },
      }),
    )
    selected.value = undefined
    succeeded(t(`requirements.${action}Done`))
    if (action === 'delete' && returnTo) await router.replace(returnTo)
    await client.invalidateQueries({ queryKey: ['projects', project] })
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button
    v-for="action in actions.filter((a) => item.allowedActions?.includes(a))"
    :key="action"
    type="button"
    class="py-1 hover:underline"
    :class="action === 'delete' ? 'text-danger' : 'text-primary'"
    :aria-label="title(action)"
    :disabled="busy"
    @click="choose(action)"
  >
    {{ t(`requirements.${action}`) }}
  </button>
  <Teleport v-if="selected" to="body">
    <Dialog open :title="title(selected)" @close="!busy && (selected = undefined)">
      <p class="font-medium [overflow-wrap:anywhere]">{{ item.name }}</p>
      <p class="mt-2 text-sm text-muted">
        {{
          t(
            selected === 'restore' && item.closedAt
              ? 'requirements.restoreClosedHint'
              : `requirements.${selected}Hint`,
          )
        }}
      </p>
      <label v-if="needsReason" class="mt-3 block text-sm"
        >{{ t('requirements.scopeReason') }}
        <Textarea v-model="reason" rows="3" maxlength="500" class="mt-1" />
      </label>
      <Alert v-if="error" class="mt-3">{{ plainError(t, error) }}</Alert>
      <template #footer>
        <Button variant="ghost" :disabled="busy" @click="selected = undefined">{{
          t('actions.cancel')
        }}</Button>
        <Button
          :variant="selected === 'delete' ? 'danger' : 'primary'"
          :pending="busy"
          :disabled="needsReason && !reason.trim()"
          @click="submit"
          >{{ t(`requirements.${selected}`) }}</Button
        >
      </template>
    </Dialog>
  </Teleport>
</template>
