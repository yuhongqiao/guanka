<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call, ApiError } from '@/api/client'
import { invalidateProject } from '@/api/query'
import type { components } from '@/api/schema'
import Button from '@/components/ui/button.vue'
import Alert from '@/components/ui/alert.vue'
import Textarea from '@/components/ui/textarea.vue'
import Select from '@/components/ui/select.vue'
import { errorText } from '@/lib/errors'

const props = defineProps<{ project: string; admin: boolean }>()
const { t, te } = useI18n()
const open = ref(false)
const pending = ref(false)
const sheet = ref('')
const roles = ['guest', 'developer', 'tester', 'product', 'business'] as const
const role = ref<(typeof roles)[number]>('guest')
const file = ref<HTMLInputElement>()
const error = ref('')
const plan = ref<components['schemas']['MemberImport']>()
watch([sheet, role], () => {
  plan.value = undefined
  error.value = ''
})
async function loadFile() {
  const input = file.value
  const source = input?.files?.[0]
  if (!input || !source) return
  input.value = ''
  plan.value = undefined
  error.value = ''
  pending.value = true
  try {
    if (source.size > 131072) {
      error.value = t('project-settings.sheetLimit')
      return
    }
    sheet.value = await source.text()
  } catch {
    error.value = t('project-settings.unreadable')
  } finally {
    pending.value = false
  }
}
async function submit(commit: boolean) {
  if (pending.value) return
  const previewId = plan.value?.previewId
  if (commit && !previewId) return
  error.value = ''
  pending.value = true
  const params = { path: { project: props.project } }
  try {
    if (commit && previewId) {
      plan.value = await call(
        api.POST('/api/projects/{project}/members/import', { params, body: { previewId } }),
      )
      await invalidateProject(props.project)
    } else {
      plan.value = await call(
        api.POST('/api/projects/{project}/members/preview', {
          params,
          body: { text: sheet.value, defaultRole: role.value },
        }),
      )
    }
  } catch (e) {
    plan.value = undefined
    error.value =
      e instanceof ApiError && e.status === 409
        ? t('project-settings.recheck')
        : e instanceof ApiError && e.status === 422
          ? t('project-settings.sheetLimit')
          : errorText(t, e)
  } finally {
    pending.value = false
  }
}
function displayRole(value?: string) {
  if (!value) return '—'
  return te(`role.${value}`) ? t(`role.${value}`) : value
}
function close() {
  open.value = false
  sheet.value = ''
  plan.value = undefined
  error.value = ''
}
</script>
<template>
  <div
    v-if="!open"
    class="flex items-center justify-between gap-4 rounded-lg border border-line bg-white px-4 py-3 text-sm"
  >
    <span class="text-muted">{{
      t(admin ? 'project-settings.bulkAdmin' : 'project-settings.bulkManager')
    }}</span>
    <Button variant="ghost" @click="open = true">{{ t('project-settings.bulk') }}</Button>
  </div>
  <section v-else class="space-y-4 rounded-lg border border-line bg-white p-5 text-sm">
    <header class="flex items-center justify-between gap-3">
      <h3 class="font-semibold">{{ t('project-settings.bulk') }}</h3>
      <Button variant="ghost" :disabled="pending" @click="close">{{ t('actions.close') }}</Button>
    </header>
    <template v-if="!plan">
      <div class="flex items-center gap-3">
        <label for="import-role">{{ t('project-settings.defaultRole') }}</label>
        <div class="w-36 shrink-0">
          <Select id="import-role" v-model="role" :disabled="pending">
            <option v-for="item in roles" :key="item" :value="item">{{ t(`role.${item}`) }}</option>
          </Select>
        </div>
        <input ref="file" type="file" accept=".csv,.tsv,.txt" class="hidden" @change="loadFile" />
        <Button class="ml-auto" variant="ghost" :disabled="pending" @click="file?.click()">{{
          t('project-settings.csv')
        }}</Button>
      </div>
      <label class="block text-muted" for="import-text">{{
        t('project-settings.sheetHint')
      }}</label>
      <Textarea
        id="import-text"
        v-model="sheet"
        class="min-h-52 font-mono leading-6"
        :placeholder="t('project-settings.sample')"
        :disabled="pending"
      />
      <div class="flex items-center justify-between">
        <span class="text-muted">{{
          t(admin ? 'project-settings.bulkAdmin' : 'project-settings.bulkManager')
        }}</span>
        <Button :disabled="!sheet.trim()" :pending="pending" @click="submit(false)">{{
          t('project-settings.preview')
        }}</Button>
      </div>
    </template>
    <template v-else>
      <p class="font-medium" role="status">
        {{
          t(plan.committed ? 'project-settings.imported' : 'project-settings.previewCount', {
            count: plan.count,
            skip: plan.items.length - plan.count,
          })
        }}
      </p>
      <div class="max-h-96 overflow-auto rounded-md border border-line">
        <table class="w-full text-left text-sm">
          <thead class="sticky bg-canvas text-muted" style="top: 0">
            <tr>
              <th
                v-for="key in ['person', 'username', 'mail', 'dept', 'role', 'outcome']"
                :key="key"
                class="bg-canvas px-3 py-2 font-medium"
              >
                {{ t(`project-settings.${key}`) }}
              </th>
            </tr>
          </thead>
          <tbody class="divide-y">
            <tr v-for="row in plan.items" :key="row.line">
              <td class="px-3 py-2">{{ row.name || '—' }}</td>
              <td class="break-all px-3 py-2">{{ row.username || '—' }}</td>
              <td class="break-all px-3 py-2">{{ row.email || '—' }}</td>
              <td class="px-3 py-2">{{ row.department || '—' }}</td>
              <td class="px-3 py-2">{{ displayRole(row.currentRole || row.role) }}</td>
              <td
                class="whitespace-nowrap px-3 py-2"
                :class="
                  ['onboard', 'add'].includes(row.action)
                    ? 'text-primary'
                    : row.action === 'member'
                      ? 'text-muted'
                      : 'text-danger'
                "
              >
                {{ t(`project-settings.outcomes.${row.action}`) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="plan.handoff" class="text-muted">{{ t('project-settings.handoffNext') }}</p>
      <div v-if="!plan.committed" class="flex items-center justify-end gap-3">
        <Button variant="ghost" :disabled="pending" @click="plan = undefined">{{
          t('project-settings.revise')
        }}</Button>
        <Button :pending="pending" :disabled="!plan.count" @click="submit(true)">{{
          t('project-settings.commit', { count: plan.count })
        }}</Button>
      </div>
    </template>
    <Alert v-if="error">{{ error }}</Alert>
  </section>
</template>
