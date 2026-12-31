<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import CountText from '@/components/CountText.vue'
import EmptyState from '@/components/EmptyState.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { activityPhrase, type ActivityNote } from '@/lib/activity'
import { showDate, showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const kinds = [
  'tasks',
  'handoffs',
  'bugs',
  'reviews',
  'cases',
  'blockers',
  'agentTasks',
  'claimable',
] as const
type Kind = (typeof kinds)[number]
type WorkRow = {
  kind: string
  id: string
  code: string
  title: string
  project: string
  projectName: string
  status: string
  dueOn?: string
  overdue: boolean
  ref?: string
  phase?: string
  version?: string
  count?: number
  applicant?: string
  at?: string
  blocked?: boolean
  blockReason?: string
}

const { t, te, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const claimError = ref<unknown>(null)
const claimed = ref<string[]>([])
const picked = ref<Kind | ''>('')
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

const kind = computed<Kind>(() => {
  const queryKind = typeof route.query.kind === 'string' ? route.query.kind : picked.value
  const value = queryKind || 'tasks'
  return (kinds as readonly string[]).includes(value) ? (value as Kind) : 'tasks'
})
const sprint = computed(() =>
  kind.value === 'tasks' && route.query.sprint === 'current' ? 'current' : '',
)

const desk = useQuery({
  queryKey: computed(() => ['my', kind.value, sprint.value]),
  queryFn: () =>
    call(
      api.GET('/api/my', {
        params: {
          query: {
            kind: kind.value,
            ...(sprint.value ? { sprint: sprint.value } : {}),
          },
        },
      }),
    ),
})

watch(
  () => desk.data.value?.counts,
  (totals) => {
    if (route.query.kind || picked.value || !totals) return
    const first = kinds.find((item) => (totals[item] ?? 0) > 0)
    if (!first || first === 'tasks') return
    picked.value = first
  },
)

const zeros = {
  tasks: 0,
  handoffs: 0,
  bugs: 0,
  reviews: 0,
  cases: 0,
  blockers: 0,
  agentTasks: 0,
  claimable: 0,
}
const counts = computed(() => desk.data.value?.counts ?? zeros)
const groups = computed(() =>
  (desk.data.value?.groups ?? [])
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => !claimed.value.includes(item.id)),
    }))
    .filter((group) => group.items.length > 0),
)
const projects = computed(() => desk.data.value?.projects ?? [])
const projectList = useQuery({
  queryKey: ['projects', ''],
  queryFn: () => call(api.GET('/api/projects', { params: { query: {} } })),
})
const canCreate = computed(() => (projectList.data.value?.allowedActions ?? []).includes('create'))
const activity = computed(() => desk.data.value?.activity ?? [])

async function claim(item: WorkRow) {
  claimError.value = null
  claimed.value = [...claimed.value, item.id]
  try {
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
        params: { path: { project: item.project, taskId: item.id } },
      }),
    )
    succeeded(translate('done.claimed'))
    await queryClient.invalidateQueries({ queryKey: ['my'] })
  } catch (err) {
    claimed.value = claimed.value.filter((id) => id !== item.id)
    claimError.value = err
  }
}

function showsIcon(kind: string) {
  return kind === 'task' || kind === 'bug' || kind === 'agentTask' || kind === 'claimable'
}

function selectKind(next: Kind) {
  picked.value = next
  const query = { ...route.query }
  if (next === 'tasks') delete query.kind
  else query.kind = next
  if (next !== 'tasks') delete query.sprint
  void router.replace({ query })
}

function toggleSprint() {
  const query = { ...route.query }
  if (query.sprint === 'current') delete query.sprint
  else query.sprint = 'current'
  void router.replace({ query })
}

function href(item: WorkRow) {
  const base = `/projects/${item.project}`
  if (item.kind === 'handoff') return `${base}/requirements/${item.code}`
  if (item.kind === 'bug') return `${base}/bugs/${item.code}`
  if (item.kind === 'review') return `${base}/reviews/${item.id}`
  if (item.kind === 'case') {
    const run = item.ref ?? ''
    const query = item.code ? `?case=${encodeURIComponent(item.code)}` : ''
    return `${base}/test-runs/${run}${query}`
  }
  if (item.kind === 'blocker') return `${base}/blockers`
  return `${base}/tasks/${item.id}`
}

function statusText(item: WorkRow) {
  if (item.kind === 'handoff') return t(`requirements.handoffStatus.${item.status}`)
  if (item.kind === 'claimable' && item.blocked) return t('my.blocked')
  if (item.kind === 'task' || item.kind === 'agentTask' || item.kind === 'claimable') {
    const key = `taskStatus.${item.status}`
    return te(key) ? t(key) : item.status
  }
  if (item.kind === 'review') {
    const key = `reviewStatus.${item.status}`
    return te(key) ? t(key) : item.status
  }
  const key = `my.item_${item.status}`
  return te(key) ? t(key) : item.status
}

function healthDot(health: string | undefined) {
  if (health === 'red') return 'bg-danger'
  if (health === 'yellow') return 'bg-warning'
  if (health === 'green') return 'bg-success'
  return ''
}

function healthText(health: string | undefined) {
  const key = `my.health_${health}`
  return health && te(key) ? t(key) : t('states.none')
}

function reasonText(list: string[] | undefined) {
  const sep = locale.value === 'en' ? ', ' : '、'
  return (list ?? [])
    .map((code) => {
      const key = `my.reason_${code}`
      return te(key) ? String(t(key)) : code
    })
    .join(sep)
}

function reviewLine(item: WorkRow) {
  const phaseKey = `phase.${item.phase ?? ''}`
  const phaseText = te(phaseKey) ? String(t(phaseKey)) : (item.phase ?? '')
  return t('my.reviewLine', {
    phase: phaseText,
    version: item.version || t('states.none'),
    count: item.count ?? 0,
    applicant: item.applicant || t('states.none'),
    time: showDate(item.at) || t('states.none'),
  })
}

function phrase(action: string, label: string, note?: ActivityNote | null) {
  if (action === 'project.status_changed') {
    const key = `my.status_${label}`
    if (te(key)) label = String(t(key))
  }
  return activityPhrase(action, label, translate, te, note)
}
</script>

<template>
  <WorkbenchPage :title="t('my.title')">
    <template #metrics>
      <button
        v-for="item in kinds"
        :key="item"
        type="button"
        class="metric"
        :class="kind === item ? 'ring-2 ring-primary' : ''"
        :aria-pressed="kind === item"
        @click="selectKind(item)"
      >
        <span class="metric-label">{{ t(`my.${item}`) }}</span>
        <span class="metric-value"><CountText :value="counts[item]" /></span>
      </button>
    </template>
    <label v-if="kind === 'tasks'" class="mb-3 flex items-center gap-2 text-sm">
      <input type="checkbox" :checked="sprint === 'current'" @change="toggleSprint" />
      {{ t('my.sprintOnly') }}
    </label>
    <AsyncState :pending="desk.isPending.value" :error="desk.error.value" @retry="desk.refetch()">
      <Alert v-if="claimError" class="mb-3">{{ plainError(translate, claimError) }}</Alert>
      <EmptyState v-if="groups.length === 0">
        <p>{{ t('my.empty') }}</p>
        <RouterLink
          v-if="projects.length === 0 && canCreate"
          class="go-person"
          to="/projects?create=1"
          >{{ t('projects.create') }}</RouterLink
        >
      </EmptyState>
      <template v-else>
        <section v-for="group in groups" :key="group.project" class="mb-6">
          <h2 class="mb-2 text-base font-semibold text-ink">{{ group.projectName }}</h2>
          <ul class="divide-y divide-line rounded-lg border border-line bg-white">
            <li v-for="item in group.items" :key="`${item.kind}-${item.id}`" class="p-3 text-sm">
              <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <RouterLink
                  v-if="item.kind === 'review'"
                  class="font-medium text-ink"
                  :to="href(item)"
                  >{{ reviewLine(item) }}</RouterLink
                >
                <template v-else>
                  <RouterLink class="whitespace-nowrap text-primary" :to="href(item)">{{
                    item.code
                  }}</RouterLink>
                  <RouterLink class="font-medium text-ink" :to="href(item)">{{
                    item.title
                  }}</RouterLink>
                </template>
                <span class="text-muted">{{ item.projectName }}</span>
                <span
                  class="status status-compact"
                  :data-status="item.kind === 'claimable' && item.blocked ? 'blocked' : item.status"
                  :title="item.kind === 'claimable' && item.blocked ? item.blockReason : undefined"
                >
                  <StatusIcon
                    v-if="showsIcon(item.kind) && !(item.kind === 'claimable' && item.blocked)"
                    :status="item.status"
                  />
                  {{ statusText(item) }}
                </span>
                <span :class="item.overdue ? 'text-danger' : 'text-muted'">{{
                  showDate(item.dueOn) || t('states.none')
                }}</span>
                <Button
                  v-if="item.kind === 'claimable'"
                  type="button"
                  data-testid="claim-task"
                  @click="claim(item)"
                  >{{ t('my.claim') }}</Button
                >
              </div>
            </li>
          </ul>
        </section>
      </template>
    </AsyncState>
    <template #aside>
      <section>
        <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.myProjects') }}</h2>
        <p v-if="projects.length === 0" class="text-sm text-muted">{{ t('my.noProjects') }}</p>
        <ul v-else class="space-y-2">
          <li v-for="item in projects" :key="item.id">
            <RouterLink
              class="block rounded-lg border border-line bg-white p-3 text-sm"
              :to="`/projects/${item.code}`"
            >
              <span
                class="block font-medium text-ink lg:line-clamp-2 lg:wrap-anywhere"
                :title="item.name"
                >{{ item.name }}</span
              >
              <span class="mt-1 flex items-center gap-2 text-muted">
                <span
                  v-if="healthDot(item.health)"
                  class="inline-block h-2.5 w-2.5 rounded-full"
                  :class="healthDot(item.health)"
                  :title="reasonText(item.healthReasons)"
                />
                {{ healthText(item.health) }}
                ·
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
                · {{ t('my.todos') }} {{ item.myTodoCount ?? 0 }}
              </span>
            </RouterLink>
          </li>
        </ul>
      </section>
      <section>
        <h2 class="mb-2 text-base font-semibold text-ink">{{ t('my.activity') }}</h2>
        <p v-if="activity.length === 0" class="text-sm text-muted">{{ t('states.none') }}</p>
        <ul v-else class="space-y-2 text-sm">
          <li v-for="row in activity" :key="row.id">
            <span>
              <ActorName :name="row.actorName" :kind="row.actorKind" :owner="row.ownerName" />
              {{ phrase(row.action, row.label, row.note) }}
            </span>
            <span class="ml-2 text-muted">{{
              showWhen(row.createdAt, new Date(), t('time.yesterday'))
            }}</span>
          </li>
        </ul>
      </section>
    </template>
  </WorkbenchPage>
</template>
