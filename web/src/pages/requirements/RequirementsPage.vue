<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import { showDate } from '@/lib/date'
import { errorText } from '@/lib/errors'
import { PHASES, canWork, statusMark } from '@/lib/phases'

const route = useRoute()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const showMove = ref(false)
const selected = ref<string[]>([])
const target = ref('')
const filters = reactive({ q: '', version: '', phase: '', priority: '', ownerId: '' })

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirements', { ...filters }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: {
          path: { project: project.value },
          query: {
            q: filters.q || undefined,
            version: filters.version || undefined,
            phase: filters.phase || undefined,
            priority: filters.priority || undefined,
            ownerId: filters.ownerId || undefined,
          },
        },
      }),
    ),
})
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const worker = computed(() => canWork(projectInfo.value?.myRole))
const openVersions = computed(() =>
  (versions.value?.items ?? []).filter((item) => item.status !== 'closed'),
)
const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const items = computed(() => page.value?.items ?? [])

function ownerName(id?: string) {
  return humans.value.find((item) => item.userId === id)?.name ?? ''
}

function phaseStatus(item: (typeof items.value)[number], phase: string) {
  return item.phases.find((row) => row.phase === phase)?.status ?? 'not_started'
}

function toggle(code: string, on: boolean) {
  selected.value = on ? [...selected.value, code] : selected.value.filter((item) => item !== code)
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

async function move() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/batch-move', {
        params: { path: { project: project.value } },
        body: { codes: selected.value, version: target.value },
      }),
    )
    showMove.value = false
    selected.value = []
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function download() {
  error.value = null
  try {
    const file = await call(
      api.GET('/api/projects/{project}/requirements-export', {
        params: {
          path: { project: project.value },
          query: {
            q: filters.q || undefined,
            version: filters.version || undefined,
            phase: filters.phase || undefined,
            priority: filters.priority || undefined,
            ownerId: filters.ownerId || undefined,
          },
        },
      }),
    )
    const blob = new Blob([file.body], { type: 'text/csv;charset=utf-8' })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = file.filename
    link.click()
    URL.revokeObjectURL(link.href)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ProjectHeader :code="project" />
  <section class="mx-auto max-w-6xl space-y-6 p-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-semibold">{{ t('requirements.title') }}</h1>
      <div class="flex gap-2">
        <Button variant="ghost" @click="download">{{ t('requirements.export') }}</Button>
        <Button v-if="worker" :disabled="selected.length === 0" @click="showMove = true">
          {{ t('requirements.move') }}
        </Button>
      </div>
    </div>
    <form
      class="grid gap-3 rounded-lg border bg-white p-4 md:grid-cols-5"
      @submit.prevent="refetch()"
    >
      <Input v-model="filters.q" name="q" :placeholder="t('requirements.search')" />
      <Select v-model="filters.version" name="version">
        <option value="">{{ t('requirements.all') }}</option>
        <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
          {{ item.code }}
        </option>
      </Select>
      <Select v-model="filters.phase" name="phase">
        <option value="">{{ t('requirements.all') }}</option>
        <option v-for="phase in PHASES" :key="phase" :value="phase">
          {{ t(`phase.${phase}`) }}
        </option>
      </Select>
      <Select v-model="filters.priority" name="priority">
        <option value="">{{ t('requirements.all') }}</option>
        <option value="low">{{ t('priority.low') }}</option>
        <option value="medium">{{ t('priority.medium') }}</option>
        <option value="high">{{ t('priority.high') }}</option>
      </Select>
      <Select v-model="filters.ownerId" name="owner">
        <option value="">{{ t('requirements.all') }}</option>
        <option v-for="member in humans" :key="member.id" :value="member.userId">
          {{ member.name }}
        </option>
      </Select>
    </form>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <AsyncState
      :pending="isPending"
      :error="loadError"
      :empty="items.length === 0"
      @retry="refetch()"
    >
      <div class="overflow-x-auto rounded-lg border bg-white">
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2"></th>
              <th class="p-2">{{ t('board.requirement') }}</th>
              <th class="p-2">{{ t('board.name') }}</th>
              <th class="p-2">{{ t('requirements.version') }}</th>
              <th class="p-2">{{ t('requirements.phase') }}</th>
              <th v-for="phase in PHASES" :key="phase" class="p-2">{{ t(`phase.${phase}`) }}</th>
              <th class="p-2">{{ t('priority.label') }}</th>
              <th class="p-2">{{ t('requirement.owner') }}</th>
              <th class="p-2">{{ t('requirements.tasks') }}</th>
              <th class="p-2">{{ t('requirements.updated') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in items" :key="item.code" class="border-b">
              <td class="p-2">
                <input
                  type="checkbox"
                  :aria-label="item.code"
                  :checked="selected.includes(item.code)"
                  @change="toggle(item.code, ($event.target as HTMLInputElement).checked)"
                />
              </td>
              <td class="p-2">
                <RouterLink
                  class="underline"
                  :to="`/projects/${project}/requirements/${item.code}`"
                >
                  {{ item.code }}
                </RouterLink>
              </td>
              <td class="p-2">{{ item.name }}</td>
              <td class="p-2">{{ item.version || t('requirements.pool') }}</td>
              <td class="p-2">
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
              </td>
              <td
                v-for="phase in PHASES"
                :key="phase"
                class="p-2"
                :title="t(`status.${phaseStatus(item, phase)}`)"
              >
                {{ statusMark(phaseStatus(item, phase)) }}
              </td>
              <td class="p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="p-2">{{ ownerName(item.ownerId) || t('states.none') }}</td>
              <td class="p-2">{{ item.taskCount }}</td>
              <td class="p-2">{{ showDate(item.updatedAt) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <Dialog :open="showMove" :title="t('requirements.move')" @close="showMove = false">
      <form class="space-y-3" @submit.prevent="move">
        <Label for="move-version">{{ t('requirements.version') }}</Label>
        <Select id="move-version" v-model="target">
          <option value="">{{ t('requirements.pool') }}</option>
          <option v-for="item in openVersions" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Button type="submit">{{ t('requirements.move') }}</Button>
      </form>
    </Dialog>
  </section>
</template>
