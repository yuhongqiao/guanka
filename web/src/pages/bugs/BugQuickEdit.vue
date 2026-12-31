<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import BugModuleSelect from '@/pages/bugs/BugModuleSelect.vue'
import Select from '@/components/ui/select.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{ project: string; item: components['schemas']['Bug'] }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const client = useQueryClient()
// Freeze the whole revision: PATCH replaces fields that are not being edited, too.
const { project, item } = props
const { code, rowVersion, title, kind, steps, version, requirement, task } = item
const moduleId = ref(item.moduleId ?? '')
const severity = ref(String(item.severity))
const priority = ref(String(item.priority))
const dueOn = ref(item.dueOn ?? '')
const busy = ref(false)
const error = ref<unknown>()
async function save() {
  if (busy.value || item.rowVersion !== props.item.rowVersion) return
  busy.value = true
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project, bug: code } },
        body: {
          rowVersion,
          title,
          kind,
          moduleId: moduleId.value,
          steps,
          version,
          requirement,
          task,
          severity: Number(severity.value),
          priority: Number(priority.value),
          dueOn: dueOn.value,
        },
      }),
    )
    succeeded(t('actions.saved'))
    emit('close')
    await client.invalidateQueries({
      queryKey: ['projects', project],
      predicate: (q) => ['bug', 'bugs', 'activity', 'board'].includes(String(q.queryKey[2])),
    })
  } catch (err) {
    error.value = err
    if (err instanceof ApiError && err.status === 409)
      await client.invalidateQueries({ queryKey: ['projects', project, 'bugs'] })
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <form
    class="space-y-2"
    data-testid="bug-quick-edit"
    @submit.prevent="save"
    @keydown.esc="!busy && emit('close')"
  >
    <Alert v-if="item.rowVersion !== props.item.rowVersion">{{ t('errors.CONFLICT') }}</Alert>
    <Alert v-else-if="error">{{ plainError(t, error) }}</Alert>
    <fieldset :disabled="busy" class="flex flex-wrap items-center justify-end gap-4">
      <BugModuleSelect
        v-model="moduleId"
        :project="project"
        class="flex max-w-64 items-center gap-2"
      />
      <label class="flex items-center gap-2"
        >{{ t('bugs.severity') }}
        <Select v-model="severity" data-testid="edit-severity"
          ><option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            {{ t(`bugs.severityLevel.${level}`) }}
          </option></Select
        >
      </label>
      <label class="flex items-center gap-2"
        >{{ t('bugs.priority') }}
        <Select v-model="priority" data-testid="edit-priority"
          ><option v-for="level in [1, 2, 3, 4]" :key="level" :value="String(level)">
            P{{ level }}
          </option></Select
        >
      </label>
      <label class="flex items-center gap-2"
        >{{ t('bugs.due') }}<Input v-model="dueOn" data-testid="edit-due" type="date"
      /></label>
      <Button variant="ghost" type="button" @click="emit('close')">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" :pending="busy" :disabled="item.rowVersion !== props.item.rowVersion">{{
        t('bugs.save')
      }}</Button>
    </fieldset>
  </form>
</template>
<style scoped>
label {
  white-space: nowrap;
}
label :is(select, input) {
  width: auto;
}
</style>
