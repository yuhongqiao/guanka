<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import type { components } from '@/api/schema'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Alert from '@/components/ui/alert.vue'
import { errorText } from '@/lib/errors'
import { confirm } from '@/lib/confirm'

const props = defineProps<{ project: string; admin: boolean }>()
const { t } = useI18n()
const pending = ref(false)
const message = ref('')
const passwords = ref<components['schemas']['InitialPassword'][]>([])
const params = { path: { project: props.project } }
const { data, error, isPending, refetch } = useQuery({
  queryKey: ['projects', props.project, 'member-setup'],
  queryFn: () => call(api.GET('/api/projects/{project}/members/setup', { params })),
})
async function run(action: () => Promise<void>) {
  pending.value = true
  message.value = ''
  try {
    await action()
    await invalidateProject(props.project)
  } catch (e) {
    message.value = errorText(t, e)
  } finally {
    pending.value = false
  }
}
type RequestRow = components['schemas']['ChangeRequest']
function describe(row: RequestRow) {
  const next = row.disable ? t('project-settings.disableMember') : t(`role.${row.role}`)
  return t('project-settings.proposal', {
    agent: row.agent,
    person: row.name,
    email: row.username || row.email,
    from: t(`role.${row.currentRole}`),
    to: next,
  })
}
async function decide(row: RequestRow, approve: boolean) {
  if (
    approve &&
    !(await confirm({
      title: t('project-settings.confirmChange'),
      body: describe(row),
      action: t('actions.confirm'),
      danger: true,
    }))
  )
    return
  await run(async () => {
    await call(
      api.POST('/api/projects/{project}/members/requests/{requestId}', {
        params: { path: { ...params.path, requestId: row.id } },
        body: { approve },
      }),
    )
  })
}
async function issue() {
  const initial = data.value?.initial ?? []
  if (
    !initial.length ||
    !(await confirm({
      title: t('project-settings.issue'),
      body: t('project-settings.issueConfirm', { count: initial.length }),
      action: t('actions.confirm'),
    }))
  )
    return
  await run(async () => {
    passwords.value = await call(
      api.POST('/api/projects/{project}/members/initial-passwords', {
        params,
        body: { ids: initial.map((item) => item.id) },
      }),
    )
  })
}
function mayLeave() {
  if (pending.value) return false
  if (!passwords.value.length) return true
  return confirm({
    title: t('project-settings.destroyTitle'),
    body: t('project-settings.onlyOnce'),
    action: t('actions.close'),
    danger: true,
  })
}
onBeforeRouteLeave(mayLeave)
onBeforeRouteUpdate(mayLeave)
async function dismiss() {
  if (await mayLeave()) passwords.value = []
}
</script>
<template>
  <AsyncState :pending="isPending" :error="error" @retry="refetch()">
    <div
      v-if="admin && data?.initial?.length"
      class="rounded-lg border border-line bg-white p-4 text-sm"
    >
      <div class="flex items-center justify-between gap-2">
        <strong>{{ t('project-settings.initialCount', { count: data.initial.length }) }}</strong>
        <Button :disabled="pending" @click="issue">{{ t('project-settings.issue') }}</Button>
      </div>
      <p class="mt-1 break-all text-muted">
        {{ data.initial.map((item) => item.username || item.email).join(' · ') }}
      </p>
    </div>
    <div
      v-if="data?.requests?.length"
      class="divide-y rounded-lg border border-line bg-white p-4 text-sm"
    >
      <h3 class="pb-2 font-semibold">{{ t('project-settings.review') }}</h3>
      <div v-for="row in data.requests" :key="row.id" class="flex items-center gap-2 py-2">
        <span class="mr-auto"
          >{{ describe(row) }}
          <span v-if="row.stale" class="text-danger">{{ t('project-settings.stale') }}</span></span
        >
        <Button variant="ghost" :disabled="pending" @click="decide(row, false)">{{
          t('project-settings.reject')
        }}</Button>
        <Button :disabled="pending || row.stale" @click="decide(row, true)">{{
          t('project-settings.apply')
        }}</Button>
      </div>
    </div>
    <Alert v-if="message">{{ message }}</Alert>
  </AsyncState>
  <Dialog :open="passwords.length > 0" :title="t('project-settings.handoff')" @close="dismiss">
    <p class="mb-3 text-sm text-muted">{{ t('project-settings.onlyOnce') }}</p>
    <div
      v-for="item in passwords"
      :key="item.username || item.email"
      class="flex flex-wrap justify-between gap-2 border-t py-2 text-sm"
    >
      <span>{{ item.username || item.email }}</span><code class="select-all">{{
        item.password
      }}</code>
    </div>
    <template #footer
      ><Button @click="passwords = []">{{ t('project-settings.savedClose') }}</Button></template
    >
  </Dialog>
</template>
