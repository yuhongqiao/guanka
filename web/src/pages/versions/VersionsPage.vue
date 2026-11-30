<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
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
import { errorText } from '@/lib/errors'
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
const scope = ref('')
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

function edit(item: Version) {
  editing.value = item.code
  scope.value = item.scope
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
    draftCode.value = ''
    draftScope.value = ''
    creating.value = false
    await invalidateProject(code.value)
  } catch (err) {
    error.value = err
  }
}

async function save(item: Version, status = item.status) {
  if (
    status === 'closed' &&
    item.status !== 'closed' &&
    !window.confirm(translate('versions.confirmClose'))
  )
    return
  error.value = null
  const planned: Record<string, string> = {}
  for (const phase of PHASES) planned[phase] = dates[phase] ?? ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/versions/{version}', {
        params: { path: { project: code.value, version: item.code } },
        body: { scope: scope.value, status, dates: planned },
      }),
    )
    editing.value = ''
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
      <form class="grid gap-3" @submit.prevent="create">
        <div>
          <Label for="version-code">{{ t('versions.code') }}</Label>
          <Input id="version-code" v-model="draftCode" class="mt-1" required />
        </div>
        <div>
          <Label for="version-scope">{{ t('versions.scope') }}</Label>
          <Textarea id="version-scope" v-model="draftScope" class="mt-1" rows="2" />
        </div>
        <Button type="submit">{{ t('versions.create') }}</Button>
      </form>
    </Sheet>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <Sheet :open="editingItem != null" :title="editingItem?.code ?? ''" @close="editing = ''">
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
        <div class="flex gap-2">
          <Button @click="save(editingItem)">{{ t('actions.save') }}</Button>
          <Button
            v-if="editingItem.status === 'open'"
            variant="ghost"
            @click="save(editingItem, 'closed')"
            >{{ t('actions.close') }}</Button
          >
          <Button v-else variant="ghost" @click="save(editingItem, 'open')">{{
            t('actions.reopen')
          }}</Button>
        </div>
      </div>
    </Sheet>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="!versions?.items.length"
      @retry="refetch()"
    >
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
        <ul class="text-sm text-muted">
          <li v-for="phase in item.phases" :key="phase.phase">
            {{ t(`phase.${phase.phase}`) }} {{ phase.plannedOn || t('states.none') }}
          </li>
        </ul>
        <Button v-if="manager" variant="ghost" @click="edit(item)">{{ t('versions.edit') }}</Button>
      </article>
    </AsyncState>
  </ListPage>
</template>
