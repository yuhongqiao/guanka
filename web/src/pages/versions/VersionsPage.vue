<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { confirm } from '@/lib/confirm'
import { errorText } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { PHASES } from '@/lib/phases'
import type { components } from '@/api/schema'

type Version = components['schemas']['Version']

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const draftCode = ref('')
const draftScope = ref('')
const editing = ref('')
const creating = ref(false)
const historyCode = ref('')
const scope = ref('')
const reason = ref('')
const dates = reactive<Record<string, string>>({})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: code.value } } })),
})
const {
  data: versions,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: code.value } } }),
    ),
})
const manager = computed(() => projectInfo.value?.myRole === 'manager')
const editingItem = computed(() =>
  (versions.value?.items ?? []).find((item) => item.code === editing.value),
)
const {
  data: changes,
  isLoading: historyPending,
  error: historyError,
  refetch: refetchHistory,
} = useQuery({
  queryKey: computed(() => ['projects', code.value, 'plan-changes', historyCode.value]),
  enabled: computed(() => historyCode.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions/{version}/plan-changes', {
        params: { path: { project: code.value, version: historyCode.value } },
      }),
    ),
})

function canEdit(item: Version) {
  return item.allowedActions?.includes('edit') === true || manager.value
}

function scopeFrom(change: { fromVersion?: string; fromKind?: string }) {
  if (change.fromVersion) return change.fromVersion
  if (change.fromKind === 'new') return t('versions.registered')
  return t('requirements.pool')
}

function edit(item: Version) {
  editing.value = item.code
  scope.value = item.scope
  reason.value = ''
  for (const phase of PHASES)
    dates[phase] = item.phases.find((row) => row.phase === phase)?.plannedOn ?? ''
}

async function create() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/versions', {
        params: { path: { project: code.value } },
        body: {
          code: draftCode.value,
          ...(draftScope.value ? { scope: draftScope.value } : {}),
        },
      }),
    )
    const made = draftCode.value
    draftCode.value = ''
    draftScope.value = ''
    creating.value = false
    succeeded(translate('versions.created', { code: made }))
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}

function closeBody(item: Version) {
  const sprints = item.activeSprints ?? []
  const base = translate('versions.confirmBody')
  if (sprints.length === 0) return base
  const lines = sprints.map((sprint) =>
    translate('versions.endSprint', {
      code: sprint.code,
      tasks: sprint.openTasks,
      bugs: sprint.openBugs,
    }),
  )
  return `${base}\n${lines.join('\n')}`
}

async function save(item: Version, status = item.status) {
  const closing = status === 'closed' && item.status !== 'closed'
  if (closing) {
    const ok = await confirm({
      title: translate('versions.confirmTitle', { code: item.code }),
      body: closeBody(item),
      action: translate('actions.close'),
      danger: true,
    })
    if (!ok) return
  }
  error.value = null
  const planned: Record<string, string> = {}
  for (const phase of PHASES) planned[phase] = dates[phase] ?? ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/versions/{version}', {
        params: { path: { project: code.value, version: item.code } },
        body: {
          scope: scope.value,
          status,
          dates: planned,
          ...(reason.value.trim() ? { reason: reason.value.trim() } : {}),
        },
      }),
    )
    editing.value = ''
    succeeded(
      closing ? translate('versions.closedDone', { code: item.code }) : translate('actions.saved'),
    )
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('versions.title')" :total="versions?.total">
    <template #actions>
      <Button v-if="manager" @click="creating = true">{{ t('versions.create') }}</Button>
    </template>
    <Sheet :open="creating" :title="t('versions.create')" @close="creating = false">
      <form id="create-version" class="grid gap-3" @submit.prevent="create">
        <div>
          <Label for="version-code">{{ t('versions.code') }}</Label>
          <Input id="version-code" v-model="draftCode" class="mt-1" required />
        </div>
        <div>
          <Label for="version-scope">{{ t('versions.scope') }}</Label>
          <Textarea id="version-scope" v-model="draftScope" class="mt-1" rows="2" />
        </div>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="creating = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="create-version">{{ t('versions.create') }}</Button>
      </template>
    </Sheet>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <Sheet :open="editingItem != null" :title="t('versions.edit')" @close="editing = ''">
      <div v-if="editingItem" class="grid gap-3">
        <Label :for="`scope-${editingItem.code}`">{{ t('versions.scope') }}</Label>
        <Textarea :id="`scope-${editingItem.code}`" v-model="scope" rows="3" />
        <p class="text-sm font-medium">{{ t('versions.dates') }}</p>
        <div class="grid gap-2 sm:grid-cols-2">
          <label v-for="phase in PHASES" :key="phase" class="text-sm">
            {{ t(`phase.${phase}`) }}
            <Input v-model="dates[phase]" type="date" class="mt-1" />
          </label>
        </div>
        <Label for="version-reason">{{ t('versions.reason') }}</Label>
        <Textarea id="version-reason" v-model="reason" rows="2" />
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      </div>
      <template v-if="editingItem" #footer>
        <Button
          v-if="editingItem.status === 'open'"
          variant="danger"
          type="button"
          @click="save(editingItem, 'closed')"
          >{{ t('actions.close') }}</Button
        >
        <Button
          v-if="editingItem.status !== 'open'"
          variant="ghost"
          type="button"
          @click="save(editingItem, 'open')"
          >{{ t('actions.reopen') }}</Button
        >
        <Button variant="ghost" type="button" @click="editing = ''">{{
          t('actions.cancel')
        }}</Button>
        <Button type="button" @click="save(editingItem)">{{ t('actions.save') }}</Button>
      </template>
    </Sheet>
    <Sheet :open="historyCode !== ''" :title="t('versions.history')" @close="historyCode = ''">
      <AsyncState
        :pending="historyPending"
        :error="historyError"
        :empty="false"
        @retry="refetchHistory()"
      >
        <p v-if="(changes?.items.length ?? 0) === 0" class="text-sm text-muted">
          {{ t('versions.historyEmpty') }}
        </p>
        <ul v-else class="space-y-3 text-sm">
          <li v-for="change in changes?.items ?? []" :key="change.id">
            <template v-if="change.kind === 'scope'">
              <p>
                {{
                  change.action === 'remove' ? t('versions.scopeRemove') : t('versions.scopeAdd')
                }}
                {{ (change.requirements ?? []).join(' ') }}
              </p>
              <p>
                {{ scopeFrom(change) }} →
                {{ change.toVersion || t('requirements.pool') }}
              </p>
              <p class="whitespace-pre-wrap">{{ change.reason }}</p>
              <p class="text-muted">{{ change.changedBy }}</p>
            </template>
            <template v-else>
              <p>
                {{ t(`phase.${change.phase}`) }}
                {{ change.oldPlanned || t('states.none') }} →
                {{ change.newPlanned || t('states.none') }}
              </p>
              <p class="whitespace-pre-wrap">{{ change.reason }}</p>
              <p class="text-muted">{{ change.changedBy }}</p>
            </template>
          </li>
        </ul>
      </AsyncState>
    </Sheet>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="!versions?.items.length"
      @retry="refetch()"
    >
      <template #empty>
        <p>{{ t('versions.empty') }}</p>
        <Button v-if="manager" @click="creating = true">{{ t('versions.create') }}</Button>
      </template>
      <article
        v-for="item in versions?.items ?? []"
        :key="item.id"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
      >
        <div class="flex items-center justify-between">
          <h2 class="font-medium">{{ item.code }}</h2>
          <span class="text-sm">{{
            item.status === 'closed' ? t('versions.closed') : t('versions.open')
          }}</span>
        </div>
        <p class="whitespace-pre-wrap text-sm">{{ item.scope }}</p>
        <p class="text-sm text-muted">
          {{ t('versions.requirements', { count: item.requirementCount ?? 0 }) }}
          {{ t('versions.released', { count: item.releasedCount ?? 0 }) }}
          {{ t('versions.planChanges', { count: item.planChanges ?? 0 }) }}
        </p>
        <ul class="text-sm text-muted">
          <li v-for="phase in item.phases" :key="phase.phase">
            {{ t(`phase.${phase.phase}`) }} {{ phase.plannedOn || t('states.none') }}
            <template v-if="phase.adjusted">
              {{ t('versions.baseline', { date: phase.baselineOn }) }}
            </template>
          </li>
        </ul>
        <div class="flex flex-wrap gap-2">
          <RouterLink
            class="inline-flex h-8 items-center text-sm text-primary"
            :to="`/projects/${code}/versions/${item.code}/delivery`"
            >{{ t('versions.delivery') }}</RouterLink
          >
          <Button variant="ghost" data-testid="plan-history" @click="historyCode = item.code">{{
            t('versions.history')
          }}</Button>
          <Button v-if="canEdit(item)" variant="ghost" @click="edit(item)">{{
            t('versions.edit')
          }}</Button>
        </div>
      </article>
    </AsyncState>
  </ListPage>
</template>
