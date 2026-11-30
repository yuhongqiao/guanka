<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Checkbox from '@/components/ui/checkbox.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showDate } from '@/lib/date'
import { errorText } from '@/lib/errors'
import { PHASES, canWork } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = computed(() => String(route.params.project))
const version = computed(() => (typeof route.query.version === 'string' ? route.query.version : ''))
const stuck = computed(() => route.query.stuck === '1')
const error = ref<unknown>(null)
const showCreate = ref(false)
const showReview = ref(false)
const name = ref('')
const priority = ref('medium')
const bodyText = ref('')
const acceptance = ref('')
const selfCheck = ref('')
const links = ref<Record<string, string>>({})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: code.value } } })),
})
const {
  data: board,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    code.value,
    'board',
    { version: version.value, stuck: stuck.value },
  ]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/board', {
        params: {
          path: { project: code.value },
          query: {
            ...(version.value ? { version: version.value } : {}),
            ...(stuck.value ? { stuck: '1' } : {}),
          },
        },
      }),
    ),
})
const { data: activity } = useQuery({
  queryKey: computed(() => ['projects', code.value, 'activity', { limit: 10 }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/activity', {
        params: { path: { project: code.value }, query: { limit: '10' } },
      }),
    ),
})
const { data: versionTasks } = useQuery({
  queryKey: computed(() => [
    'projects',
    code.value,
    'tasks',
    { requirement: 'none', version: board.value?.version?.code },
  ]),
  enabled: computed(() => showReview.value && Boolean(board.value?.version?.code)),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks', {
        params: {
          path: { project: code.value },
          query: {
            requirement: 'none',
            version: board.value?.version?.code ?? '',
            phase: board.value?.currentPhase ?? '',
            limit: '200',
          },
        },
      }),
    ),
})

const openVersionTasks = computed(() =>
  (versionTasks.value?.items ?? []).filter(
    (task) =>
      task.status !== 'pending_review' && task.status !== 'passed' && task.status !== 'cancelled',
  ),
)
const reviewItems = computed(() => {
  const phase = board.value?.currentPhase
  if (!phase) return []
  const index = PHASES.indexOf(phase as (typeof PHASES)[number])
  return (board.value?.requirements ?? []).filter((row) => row.phases[index] === 'in_progress')
})

function setVersion(next: string) {
  void router.replace({ query: { ...route.query, version: next || undefined } })
}

function toggleStuck(event: Event) {
  const on = (event.target as HTMLInputElement).checked
  void router.replace({ query: { ...route.query, stuck: on ? '1' : undefined } })
}

async function register() {
  error.value = null
  try {
    const created = await call(
      api.POST('/api/projects/{project}/requirements', {
        params: { path: { project: code.value } },
        body: {
          name: name.value,
          priority: priority.value,
          ...(board.value?.version?.code ? { version: board.value.version.code } : {}),
          ...(bodyText.value ? { body: bodyText.value } : {}),
          ...(acceptance.value ? { acceptance: acceptance.value } : {}),
        },
      }),
    )
    showCreate.value = false
    name.value = ''
    bodyText.value = ''
    acceptance.value = ''
    await invalidateProject(code.value)
    await router.push(`/projects/${code.value}/requirements/${created.code}`)
  } catch (err) {
    error.value = err
  }
}

async function requestReview() {
  error.value = null
  try {
    const review = await call(
      api.POST('/api/projects/{project}/reviews', {
        params: { path: { project: code.value } },
        body: {
          ...(board.value?.version?.code ? { version: board.value.version.code } : {}),
          phase: board.value?.currentPhase ?? '',
          ...(selfCheck.value ? { selfCheck: selfCheck.value } : {}),
          items: reviewItems.value.map((row) => {
            const lines = (links.value[row.code] ?? '')
              .split('\n')
              .map((line) => line.trim())
              .filter(Boolean)
            return lines.length
              ? { requirement: row.code, links: lines }
              : { requirement: row.code }
          }),
        },
      }),
    )
    showReview.value = false
    await invalidateProject(code.value)
    await router.push(`/projects/${code.value}/reviews/${review.id}`)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ProjectHeader :code="code">
    <div class="flex flex-wrap items-center gap-3 text-sm text-neutral-600">
      <label
        class="flex items-center gap-2 rounded-lg bg-white px-3 py-1.5 ring-1 ring-neutral-200"
      >
        <span class="shrink-0">{{ t('board.switchVersion') }}</span>
        <span class="w-28">
          <Select :model-value="board?.version?.code ?? ''" @update:model-value="setVersion">
            <option v-for="item in board?.versions ?? []" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </span>
      </label>
      <span class="text-sm">{{ t('board.blockers') }} {{ board?.blockers?.length ?? 0 }}</span>
    </div>
  </ProjectHeader>
  <section class="mx-auto max-w-6xl space-y-6 p-6">
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <p v-if="!board?.version">{{ t('board.noVersion') }}</p>
      <template v-else>
        <div class="flex items-center justify-between">
          <h1 class="text-xl font-semibold">{{ t('board.gates') }}</h1>
          <Button v-if="canWork(projectInfo?.myRole)" @click="showCreate = true">{{
            t('board.register')
          }}</Button>
        </div>
        <ol class="flex flex-wrap gap-3">
          <li
            v-for="gate in board.gates"
            :key="gate.phase"
            class="gate"
            :class="{ 'gate-current': gate.phase === board.currentPhase }"
            :data-testid="`gate-${gate.phase}`"
          >
            <StatusMark :status="gate.status" :label="t(`phase.${gate.phase}`)" />
            <p class="mt-1 text-xs text-neutral-500">
              <span v-if="gate.passedOn">{{
                t('board.passedOn', { date: showDate(gate.passedOn) })
              }}</span>
              <span v-else-if="gate.plannedOn">{{
                t('board.plan', { date: gate.plannedOn })
              }}</span>
            </p>
            <p class="text-xs">{{ gate.approvers.join('、') }}</p>
            <Button
              v-if="gate.phase === board.currentPhase && canWork(projectInfo?.myRole)"
              class="mt-2"
              variant="ghost"
              @click="showReview = true"
            >
              {{ t('board.request') }}
            </Button>
          </li>
        </ol>
        <div class="flex items-center justify-between">
          <h2 class="font-medium">{{ t('board.matrix') }}</h2>
          <label class="flex items-center gap-2 text-sm">
            <Checkbox :checked="stuck" @change="toggleStuck" />
            {{ t('board.stuck') }}
          </label>
        </div>
        <div class="overflow-x-auto rounded-lg border bg-white">
          <table class="w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('board.requirement') }}</th>
                <th class="p-2">{{ t('board.name') }}</th>
                <th v-for="phase in PHASES" :key="phase" class="p-2">{{ t(`phase.${phase}`) }}</th>
                <th class="p-2">{{ t('board.tasks') }}</th>
                <th class="p-2">{{ t('board.blocker') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="board.requirements.length === 0">
                <td class="text-center text-neutral-500" :colspan="PHASES.length + 4">
                  {{ t('states.empty') }}
                </td>
              </tr>
              <tr v-for="row in board.requirements" :key="row.code" class="border-b">
                <td class="p-2">
                  <RouterLink :to="`/projects/${code}/requirements/${row.code}`">{{
                    row.code
                  }}</RouterLink>
                </td>
                <td class="p-2">{{ row.name }}</td>
                <td
                  v-for="(status, index) in row.phases"
                  :key="PHASES[index]"
                  class="p-2 text-center"
                  :data-testid="`cell-${row.code}-${PHASES[index]}`"
                >
                  <StatusMark compact :status="status" />
                </td>
                <td class="p-2">{{ row.taskDone }}/{{ row.taskTotal }}</td>
                <td class="p-2">{{ row.blocker || t('states.none') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div
          class="grid gap-4"
          :class="board.blockers.length ? 'md:grid-cols-2' : 'md:grid-cols-1'"
        >
          <section v-if="board.blockers.length" class="rounded-2xl border bg-white p-4">
            <h2 class="font-medium">{{ t('board.blockers') }}</h2>
            <ul class="mt-3 space-y-2 text-sm">
              <li
                v-for="item in board.blockers"
                :key="item.id"
                class="rounded-lg bg-neutral-50 p-3"
              >
                {{ item.summary }} · {{ item.waitingOn }}
              </li>
            </ul>
          </section>
          <section class="rounded-2xl border bg-white p-4">
            <h2 class="font-medium">{{ t('activity.title') }}</h2>
            <ul class="mt-3 space-y-2 text-sm">
              <li
                v-for="item in activity?.items ?? []"
                :key="item.id"
                class="flex items-baseline gap-2"
              >
                <ActorName
                  class="shrink-0 font-medium"
                  :name="item.actorName"
                  :kind="item.actorKind"
                  :owner="item.ownerName"
                />
                <span class="min-w-0 flex-1 truncate text-neutral-600">{{
                  item.label || item.action
                }}</span>
                <time class="shrink-0 text-xs text-neutral-400">{{
                  showDate(item.createdAt)
                }}</time>
              </li>
              <li v-if="!activity?.items.length" class="text-neutral-500">
                {{ t('activity.empty') }}
              </li>
            </ul>
          </section>
        </div>
      </template>
    </AsyncState>
    <Dialog :open="showCreate" :title="t('board.register')" @close="showCreate = false">
      <form class="space-y-3" @submit.prevent="register">
        <Label for="req-name">{{ t('board.name') }}</Label>
        <Input id="req-name" v-model="name" required />
        <Label for="req-priority">{{ t('priority.label') }}</Label>
        <Select id="req-priority" v-model="priority">
          <option value="low">{{ t('priority.low') }}</option>
          <option value="medium">{{ t('priority.medium') }}</option>
          <option value="high">{{ t('priority.high') }}</option>
        </Select>
        <Label for="board-body">{{ t('requirement.body') }}</Label>
        <Textarea id="board-body" v-model="bodyText" rows="4" />
        <Label for="board-acceptance">{{ t('requirement.acceptance') }}</Label>
        <Textarea id="board-acceptance" v-model="acceptance" rows="3" />
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Button type="submit">{{ t('actions.create') }}</Button>
      </form>
    </Dialog>
    <Dialog :open="showReview" :title="t('board.request')" @close="showReview = false">
      <form class="space-y-3" @submit.prevent="requestReview">
        <p v-if="openVersionTasks.length" class="text-sm">{{ t('board.versionTasks') }}</p>
        <ul class="text-sm">
          <li v-for="task in openVersionTasks" :key="task.id">{{ task.ref }} {{ task.name }}</li>
        </ul>
        <div v-for="row in reviewItems" :key="row.code">
          <Label :for="`links-${row.code}`">{{ row.code }} {{ t('board.links') }}</Label>
          <Textarea :id="`links-${row.code}`" v-model="links[row.code]" rows="2" />
        </div>
        <Label for="self-check">{{ t('board.selfCheck') }}</Label>
        <Textarea id="self-check" v-model="selfCheck" rows="3" />
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Button type="submit">{{ t('board.request') }}</Button>
      </form>
    </Dialog>
  </section>
</template>
