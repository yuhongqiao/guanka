<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ProjectProfileForm, { type ProjectProfile } from '@/components/ProjectProfileForm.vue'
import AsyncState from '@/components/AsyncState.vue'
import SettingsPage from '@/components/templates/SettingsPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Tabs from '@/components/ui/tabs.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { syncFailureText } from '@/lib/syncReason'
import { downloadRepoTemplate } from '@/lib/template-download'
import { confirm } from '@/lib/confirm'
import { errorText, fieldMessage } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { PHASES, projectWritable } from '@/lib/phases'

import AgentGrants from './AgentGrants.vue'
import MemberImport from './MemberImport.vue'
import MemberSetup from './MemberSetup.vue'

const route = useRoute()
const router = useRouter()
const { t, te } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function lastSyncResult(ok: boolean, reason?: string): string {
  if (ok) return translate('project-settings.syncOk')
  return syncFailureText(reason, translate('project-settings.syncFailed'), translate, te)
}
const project = computed(() => String(route.params.project))
const tab = computed(() => (typeof route.query.tab === 'string' ? route.query.tab : 'general'))
const error = ref<unknown>(null)
const profileError = ref<unknown>(null)
const missingAccount = ref(false)
const email = ref('')
const role = ref('developer')
const criteria = ref<Record<string, string>>({})
const passRule = ref<Record<string, string>>({})
const picked = ref<Record<string, string[]>>({})
const agentName = ref('')
const agentKind = ref('claude')
const agentRole = ref('developer')
const agentOwner = ref('')
const createdToken = ref('')
const createdMcp = ref('')
const webhookOnce = ref('')
const copiedWhat = ref('')
const guide = ref('claude')
const memberRole = reactive<Record<string, string>>({})
const phaseBase = ref<{
  project: string
  phases: Record<string, { criteria: string; passRule: string; picked: string }>
}>({ project: '', phases: {} })
const memberBase = ref<{ project: string; roles: Record<string, string> }>({
  project: '',
  roles: {},
})

const {
  data: info,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const meQuery = useQuery({
  queryKey: ['me'],
  queryFn: () => call(api.GET('/api/auth/me')),
})
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})
const { data: phaseRows } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'phases']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/phases', { params: { path: { project: project.value } } }),
    ),
})
const admin = computed(() => meQuery.data.value?.isAdmin === true)
const { data: agents } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'agents']),
  enabled: computed(() => info.value?.myRole === 'manager' || admin.value),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/agents', { params: { path: { project: project.value } } }),
    ),
})

const tokenOpen = computed(() => createdToken.value !== '')
const manager = computed(() => info.value?.myRole === 'manager')
const canEdit = computed(() => {
  const actions = info.value?.allowedActions
  if (actions) return actions.includes('edit')
  return info.value?.myRole === 'manager'
})
const canChangeStatus = computed(() => {
  const actions = info.value?.allowedActions
  if (actions) return actions.includes('edit') || actions.includes('status')
  return info.value?.myRole === 'manager'
})
const writable = computed(() => projectWritable(info.value?.status) && manager.value)
const { data: departments } = useQuery({
  queryKey: ['departments'],
  queryFn: async () => {
    try {
      return await call(api.GET('/api/departments'))
    } catch {
      return { items: [] }
    }
  },
})
const departmentItems = computed(() => departments.value?.items ?? [])
const settingsProfile = computed<ProjectProfile>(() => {
  const row = info.value
  return {
    code: row?.code ?? project.value,
    name: row?.name ?? '',
    status: row?.status || 'active',
    departmentId: row?.departmentId ?? '',
    ownerId: row?.ownerId ?? '',
    ownerName: row?.ownerName ?? '',
    startsOn: (row?.startsOn ?? '').slice(0, 10),
    endsOn: (row?.endsOn ?? '').slice(0, 10),
    summary: row?.summary ?? '',
  }
})
const ownerOptions = computed(() => {
  const options = (members.value?.items ?? [])
    .filter(
      (item) =>
        item.kind === 'human' && item.role === 'manager' && item.status === 'active' && item.userId,
    )
    .map((item) => ({ id: item.userId ?? '', name: item.name }))
  const current = info.value?.ownerId
  if (current && !options.some((item) => item.id === current)) {
    options.unshift({ id: current, name: info.value?.ownerName || current })
  }
  return options
})

watch(
  phaseRows,
  (rows) => {
    if (!rows) return
    const code = project.value
    const same = phaseBase.value.project === code
    const phases = same ? { ...phaseBase.value.phases } : {}
    for (const row of rows) {
      const base = phases[row.phase]
      const currentPicked = (picked.value[row.phase] ?? []).join('\0')
      const dirty =
        same &&
        base !== undefined &&
        ((criteria.value[row.phase] ?? '') !== base.criteria ||
          (passRule.value[row.phase] ?? '') !== base.passRule ||
          currentPicked !== base.picked)
      if (dirty) continue
      const ids = row.approvers.map((item) => item.userId ?? '').filter(Boolean)
      criteria.value[row.phase] = row.criteria.join('\n')
      passRule.value[row.phase] = row.passRule
      picked.value[row.phase] = ids
      phases[row.phase] = {
        criteria: row.criteria.join('\n'),
        passRule: row.passRule,
        picked: ids.join('\0'),
      }
    }
    phaseBase.value = { project: code, phases }
  },
  { immediate: true },
)

watch(
  members,
  (page) => {
    if (!page) return
    const code = project.value
    const roles =
      memberBase.value.project === code
        ? { ...memberBase.value.roles }
        : ({} as Record<string, string>)
    for (const member of page.items) {
      const base = roles[member.id]
      if (base !== undefined && memberRole[member.id] !== base) continue
      memberRole[member.id] = member.role
      roles[member.id] = member.role
    }
    memberBase.value = { project: code, roles }
  },
  { immediate: true },
)

function usedAt(value: string | undefined): string {
  if (!value) return translate('states.none')
  return showWhen(value, new Date(), translate('time.yesterday'))
}

function forgetToken() {
  createdToken.value = ''
  createdMcp.value = ''
  copiedWhat.value = ''
}

function forgetWebhook() {
  webhookOnce.value = ''
}

async function confirmDiscardToken(): Promise<boolean> {
  if (!createdToken.value) return true
  const ok = await confirm({
    title: translate('project-settings.closeTokenTitle'),
    body: translate('project-settings.closeTokenBody'),
    action: translate('actions.close'),
    danger: true,
  })
  if (!ok) return false
  forgetToken()
  return true
}

async function confirmDiscardWebhook(): Promise<boolean> {
  if (!webhookOnce.value) return true
  const ok = await confirm({
    title: translate('project-settings.closeWebhookTitle'),
    body: translate('project-settings.closeWebhookBody'),
    action: translate('actions.close'),
    danger: true,
  })
  if (!ok) return false
  forgetWebhook()
  return true
}

const agentCan = [
  'project-settings.canView',
  'project-settings.canPlan',
  'project-settings.canWork',
  'project-settings.canTest',
  'project-settings.canTrack',
  'project-settings.canRelease',
  'project-settings.canComment',
  'project-settings.canReview',
  'project-settings.canClose',
] as const

const agentCannot = [
  'project-settings.cannotApprove',
  'project-settings.cannotSkip',
  'project-settings.cannotCloseBug',
  'project-settings.cannotFinishDependency',
  'project-settings.cannotBackfill',
  'project-settings.cannotReadSecret',
  'project-settings.cannotJoinPassed',
  'project-settings.cannotGovern',
  'project-settings.cannotMovePassed',
  'project-settings.cannotManage',
] as const

onBeforeRouteLeave(async () => {
  if (!(await confirmDiscardToken())) return false
  return confirmDiscardWebhook()
})
onBeforeRouteUpdate(async (to) => {
  if (!createdToken.value && !webhookOnce.value) return true
  const nextTab = typeof to.query.tab === 'string' ? to.query.tab : 'general'
  if (String(to.params.project ?? '') === project.value && nextTab === tab.value) return true
  if (!(await confirmDiscardToken())) return false
  return confirmDiscardWebhook()
})
const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const tabs = computed(() => {
  const items = [
    { id: 'general', label: t('project-settings.general') },
    { id: 'members', label: t('project-settings.members') },
    { id: 'phases', label: t('project-settings.phases') },
  ]
  if (manager.value || admin.value)
    items.push({ id: 'agents', label: t('project-settings.agents') })
  items.push({ id: 'repo', label: t('project-settings.repo') })
  items.push({ id: 'methodology', label: t('project-settings.methodology') })
  return items
})

function setTab(next: string) {
  void router.replace({ query: { tab: next } })
}

const skipped = ref<string[]>([])
const sprintDays = ref('14')
const digestEnabled = ref(false)
const digestAt = ref('09:00')
const remindDays = ref('2')
const { data: methodology } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'methodology']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/settings/methodology', {
        params: { path: { project: project.value } },
      }),
    ),
  enabled: computed(() => tab.value === 'methodology'),
})
watch(methodology, (value) => {
  if (!value) return
  skipped.value = [...value.skippedPhases]
  sprintDays.value = String(value.sprintDays)
  digestEnabled.value = value.digestEnabled
  digestAt.value = value.digestAt
  remindDays.value = String(value.reviewRemindDays)
})

const repoUrl = ref('')
const repoBranch = ref('main')
const repoDir = ref('docs')
const repoConvention = ref<'zh' | 'en'>('zh')
const repoCredential = ref('')
const rotateWebhook = ref(false)
const webhookOpen = computed(() => webhookOnce.value !== '')
const {
  data: repo,
  isPending: repoPending,
  error: repoError,
  refetch: refetchRepo,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'repo']),
  enabled: computed(() => tab.value === 'repo'),
  queryFn: () =>
    call(api.GET('/api/projects/{project}/repo', { params: { path: { project: project.value } } })),
})
watch(repo, (row) => {
  if (!row?.bound) return
  repoUrl.value = row.url ?? ''
  repoBranch.value = row.branch || 'main'
  repoDir.value = row.docDir || 'docs'
  repoConvention.value = row.convention === 'en' ? 'en' : 'zh'
})
const canEditRepo = computed(() => repo.value?.allowedActions.includes('edit') ?? false)
const canSyncRepo = computed(() => repo.value?.allowedActions.includes('sync') ?? false)

async function saveRepo() {
  error.value = null
  try {
    const saved = await call(
      api.PUT('/api/projects/{project}/repo', {
        params: { path: { project: project.value } },
        body: {
          url: repoUrl.value,
          branch: repoBranch.value,
          docDir: repoDir.value,
          convention: repoConvention.value,
          ...(repoCredential.value ? { credential: repoCredential.value } : {}),
          ...(rotateWebhook.value ? { rotateWebhook: true } : {}),
        },
      }),
    )
    repoCredential.value = ''
    rotateWebhook.value = false
    if (saved.webhookSecret) webhookOnce.value = saved.webhookSecret
    succeeded(translate('actions.saved'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

async function syncNow() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/repo/sync', {
        params: { path: { project: project.value } },
      }),
    )
    succeeded(translate('project-settings.synced'))
  } catch (err) {
    error.value = err
  }
  await invalidateProject(project.value)
}

function toggleSkip(phase: string, on: boolean) {
  skipped.value = on
    ? [...skipped.value.filter((item) => item !== phase), phase]
    : skipped.value.filter((item) => item !== phase)
}

async function saveMethodology() {
  error.value = null
  try {
    await call(
      api.PUT('/api/projects/{project}/settings/methodology', {
        params: { path: { project: project.value } },
        body: {
          skippedPhases: skipped.value,
          sprintDays: Number(sprintDays.value),
          digestEnabled: digestEnabled.value,
          digestAt: digestAt.value,
          reviewRemindDays: Number(remindDays.value),
        },
      }),
    )
    succeeded(translate('actions.saved'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

async function downloadTemplate() {
  error.value = null
  try {
    await downloadRepoTemplate(project.value)
  } catch (err) {
    error.value = err
  }
}

async function saveProfile(draft: ProjectProfile) {
  profileError.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}', {
        params: { path: { project: project.value } },
        body: {
          name: draft.name.trim(),
          summary: draft.summary,
          departmentId: draft.departmentId,
          startsOn: draft.startsOn,
          endsOn: draft.endsOn,
          status: draft.status,
          ...(draft.ownerId ? { ownerId: draft.ownerId } : {}),
        },
      }),
    )
    succeeded(translate('actions.saved'))
    await invalidateProject(project.value)
  } catch (err) {
    profileError.value = err
  }
}

const directory = useQuery({
  queryKey: ['users', 'directory'],
  enabled: computed(() => tab.value === 'members'),
  retry: false,
  queryFn: () =>
    call(
      api.GET('/api/users', {
        params: { query: { limit: '200', offset: '0', status: 'active' } },
      }),
    ),
})
const candidates = computed(() => {
  const taken = new Set((members.value?.items ?? []).map((item) => item.userId).filter(Boolean))
  return (directory.data.value?.items ?? []).filter(
    (item) => (item.username || item.email) && !taken.has(item.id),
  )
})

async function addMember() {
  error.value = null
  missingAccount.value = false
  try {
    await call(
      api.POST('/api/projects/{project}/members', {
        params: { path: { project: project.value } },
        body: {
          ...(email.value.includes('@') ? { email: email.value } : { username: email.value }),
          role: role.value,
        },
      }),
    )
    email.value = ''
    succeeded(translate('done.added'))
    await invalidateProject(project.value)
  } catch (err) {
    missingAccount.value = err instanceof ApiError && err.code === 'NOT_FOUND'
    error.value = missingAccount.value ? null : err
  }
}

async function updateMember(id: string, nextRole: string, status: string) {
  const previous = memberBase.value.roles[id]
  memberRole[id] = nextRole
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/members/{memberId}', {
        params: { path: { project: project.value, memberId: id } },
        body: { role: nextRole, status },
      }),
    )
    memberBase.value = {
      project: project.value,
      roles: { ...memberBase.value.roles, [id]: nextRole },
    }
    succeeded(translate('actions.saved'))
    await invalidateProject(project.value)
  } catch (err) {
    if (previous !== undefined) memberRole[id] = previous
    error.value = err
  }
}

function toggleApprover(phase: string, id: string, on: boolean) {
  const current = new Set(picked.value[phase] ?? [])
  if (on) current.add(id)
  else current.delete(id)
  picked.value[phase] = [...current]
}

async function savePhase(phase: string) {
  error.value = null
  try {
    await call(
      api.PUT('/api/projects/{project}/phases/{phase}', {
        params: { path: { project: project.value, phase } },
        body: {
          passRule: passRule.value[phase] ?? 'all',
          criteria: (criteria.value[phase] ?? '')
            .split('\n')
            .map((line) => line.trim())
            .filter(Boolean),
          approverIds: picked.value[phase] ?? [],
        },
      }),
    )
    succeeded(translate('actions.saved'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

const agentOwners = computed(() =>
  (members.value?.items ?? [])
    .filter(
      (item) =>
        item.kind === 'human' &&
        item.status === 'active' &&
        Boolean(item.userId) &&
        ['manager', 'developer', 'tester'].includes(item.role),
    )
    .map((item) => ({ id: item.userId ?? '', name: item.name })),
)
watch(
  [agentOwners, () => meQuery.data.value?.id],
  () => {
    const options = agentOwners.value
    const self = meQuery.data.value?.id ?? ''
    if (agentOwner.value && options.some((item) => item.id === agentOwner.value)) return
    agentOwner.value = self && options.some((item) => item.id === self) ? self : ''
  },
  { immediate: true },
)

async function createAgent() {
  if (!agentOwner.value) return
  error.value = null
  try {
    const created = await call(
      api.POST('/api/projects/{project}/agents', {
        params: { path: { project: project.value } },
        body: {
          name: agentName.value,
          kind: agentKind.value,
          role: agentRole.value,
          ownerId: agentOwner.value,
        },
      }),
    )
    copiedWhat.value = ''
    createdMcp.value = created.mcpJson
    createdToken.value = created.token
    guide.value =
      agentKind.value === 'codex' || agentKind.value === 'claude' ? agentKind.value : 'other'
    agentName.value = ''
    succeeded(translate('project-settings.agentAdded'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

const endpoint = computed(() => {
  try {
    const parsed = JSON.parse(createdMcp.value) as {
      mcpServers?: { guanka?: { url?: string } }
    }
    return parsed.mcpServers?.guanka?.url ?? ''
  } catch {
    return ''
  }
})
const cursorConfig = computed(() =>
  JSON.stringify(
    {
      mcpServers: {
        guanka: {
          url: endpoint.value,
          headers: { Authorization: `Bearer ${createdToken.value}` },
        },
      },
    },
    null,
    2,
  ),
)
const codexConfig = computed(
  () => `[mcp_servers.guanka]\nurl = "${endpoint.value}"\nbearer_token_env_var = "GUANKA_TOKEN"\n`,
)
const otherConfig = computed(() => `${endpoint.value}\nAuthorization: Bearer ${createdToken.value}`)
const guideConfig = computed(() => {
  if (guide.value === 'cursor') return cursorConfig.value
  if (guide.value === 'codex') return codexConfig.value
  if (guide.value === 'other') return otherConfig.value
  return createdMcp.value
})
const guideSteps = computed(() => {
  if (guide.value === 'cursor') return translate('project-settings.stepsCursor')
  if (guide.value === 'codex') return translate('project-settings.stepsCodex')
  if (guide.value === 'other') return translate('project-settings.stepsOther')
  return translate('project-settings.stepsClaude')
})

async function copyText(value: string, key: string) {
  try {
    await navigator.clipboard.writeText(value)
    copiedWhat.value = key
  } catch {
    copiedWhat.value = ''
  }
}

async function revoke(agent: { id: string; name: string }) {
  const ok = await confirm({
    title: translate('project-settings.revokeTitle', { name: agent.name }),
    body: translate('project-settings.revokeBody'),
    action: translate('actions.revoke'),
    danger: true,
  })
  if (!ok) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/agents/{agentId}/revoke', {
        params: { path: { project: project.value, agentId: agent.id } },
      }),
    )
    succeeded(translate('project-settings.revoked'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <SettingsPage>
    <template #nav>
      <button
        v-for="item in tabs"
        :key="item.id"
        type="button"
        class="rounded-md px-3 py-1.5 text-left text-sm"
        :class="tab === item.id ? 'bg-primary-soft font-medium text-primary' : 'text-muted'"
        @click="setTab(item.id)"
      >
        {{ item.label }}
      </button>
    </template>
    <h1 class="text-xl font-semibold text-ink">{{ t('project-settings.title') }}</h1>
    <Alert v-if="missingAccount">
      {{ t('project-settings.missingAccount') }}
      <RouterLink v-if="directory.data.value" class="underline" to="/org/users">{{
        t('nav.users')
      }}</RouterLink>
    </Alert>
    <Alert v-else-if="error">{{ errorText(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <div
        v-if="tab === 'general' && info"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
      >
        <ProjectProfileForm
          :profile="settingsProfile"
          :departments="departmentItems"
          :owners="ownerOptions"
          :editable="canEdit"
          :status-editable="canChangeStatus"
          :error="profileError"
          show-save
          @save="saveProfile"
        />
        <div class="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            variant="ghost"
            data-testid="template-download"
            @click="downloadTemplate"
          >
            {{ t('project-settings.downloadTemplate') }}
          </Button>
          <RouterLink v-if="info?.onboarding" :to="`/projects/${project}/onboarding`">
            {{ t('project-settings.continueOnboarding') }}
          </RouterLink>
        </div>
      </div>
      <div v-else-if="tab === 'members'" class="space-y-4">
        <MemberSetup
          v-if="(manager || admin) && projectWritable(info?.status)"
          :key="project"
          :project="project"
          :admin="admin"
        />
        <MemberImport
          v-if="writable"
          :key="project + '-import'"
          :project="project"
          :admin="admin"
        />
        <form
          v-if="writable"
          class="flex items-center gap-2 rounded-lg border border-line bg-white p-3"
          @submit.prevent="addMember"
        >
          <Label v-if="candidates.length" class="sr-only" for="member-pick">{{
            t('project-settings.pick')
          }}</Label>
          <Select
            v-if="candidates.length"
            id="member-pick"
            class="min-w-0 flex-1"
            :model-value="email"
            @update:model-value="email = String($event)"
          >
            <option value="">{{ t('project-settings.pick') }}</option>
            <option
              v-for="person in candidates"
              :key="person.id"
              :value="person.username || person.email"
            >
              {{ person.name }} · {{ person.username || person.email }}
            </option>
          </Select>
          <Label class="sr-only" for="member-email">{{ t('project-settings.email') }}</Label>
          <Input
            id="member-email"
            v-model="email"
            :placeholder="t('project-settings.email')"
            class="min-w-0 flex-1"
            type="text"
            required
          />
          <Label class="sr-only" for="member-role">{{ t('project-settings.role') }}</Label>
          <div class="w-36 shrink-0">
            <Select id="member-role" v-model="role">
              <option
                v-for="item in ['manager', 'developer', 'tester', 'product', 'business', 'guest']"
                :key="item"
                :value="item"
              >
                {{ t(`role.${item}`) }}
              </option>
            </Select>
          </div>
          <Button class="shrink-0" type="submit">{{ t('actions.add') }}</Button>
        </form>
        <ul class="divide-y rounded-lg border bg-white">
          <li
            v-for="member in members?.items ?? []"
            :key="member.id"
            class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm"
          >
            <span>
              <RouterLink
                v-if="member.userId && directory.data.value"
                class="underline"
                :to="`/org/users/${member.userId}`"
                >{{ member.name }}</RouterLink
              >
              <template v-else>{{ member.name }}</template>
              · {{ t(`role.${memberRole[member.id] ?? member.role}`) }}
              <span v-if="member.username || member.email" class="ml-3 text-xs text-muted">{{
                member.username || member.email
              }}</span>
            </span>
            <div v-if="writable && member.kind === 'human'" class="flex w-52 items-center gap-2">
              <Label class="sr-only" :for="`member-role-${member.id}`">{{
                t('project-settings.role')
              }}</Label>
              <Select
                :id="`member-role-${member.id}`"
                :model-value="memberRole[member.id] ?? member.role"
                @update:model-value="updateMember(member.id, $event, member.status)"
              >
                <option
                  v-for="item in ['manager', 'developer', 'tester', 'product', 'business', 'guest']"
                  :key="item"
                  :value="item"
                >
                  {{ t(`role.${item}`) }}
                </option>
              </Select>
              <Button
                variant="ghost"
                class="shrink-0 whitespace-nowrap"
                @click="
                  updateMember(
                    member.id,
                    memberRole[member.id] ?? member.role,
                    member.status === 'active' ? 'disabled' : 'active',
                  )
                "
              >
                {{ member.status === 'active' ? t('org-users.disable') : t('org-users.restore') }}
              </Button>
            </div>
          </li>
        </ul>
      </div>
      <div v-else-if="tab === 'phases' && phaseRows" class="space-y-4">
        <article
          v-for="phase in PHASES"
          :key="phase"
          class="space-y-2 rounded-lg border bg-white p-4"
        >
          <h2 class="font-medium">{{ t(`phase.${phase}`) }}</h2>
          <Label :for="`rule-${phase}`">{{ t('project-settings.passRule') }}</Label>
          <Select :id="`rule-${phase}`" v-model="passRule[phase]" :disabled="!writable">
            <option value="all">{{ t('project-settings.passAll') }}</option>
            <option value="any">{{ t('project-settings.passAny') }}</option>
          </Select>
          <Label :for="`criteria-${phase}`">{{ t('project-settings.criteria') }}</Label>
          <Textarea
            :id="`criteria-${phase}`"
            v-model="criteria[phase]"
            rows="3"
            :disabled="!writable"
          />
          <fieldset>
            <legend class="text-sm">{{ t('project-settings.approvers') }}</legend>
            <label v-for="member in humans" :key="member.id" class="mr-3 text-sm">
              <input
                type="checkbox"
                :checked="(picked[phase] ?? []).includes(member.userId ?? '')"
                :disabled="!writable"
                @change="
                  toggleApprover(
                    phase,
                    member.userId ?? '',
                    ($event.target as HTMLInputElement).checked,
                  )
                "
              />
              {{ member.name }}
            </label>
          </fieldset>
          <Button v-if="writable" @click="savePhase(phase)">{{ t('actions.save') }}</Button>
        </article>
      </div>
      <div v-else-if="tab === 'agents' && (manager || admin)" class="space-y-4">
        <form
          v-if="writable"
          class="grid gap-3 rounded-lg border bg-white p-4 sm:grid-cols-2"
          @submit.prevent="createAgent"
        >
          <div class="sm:col-span-2">
            <Label for="agent-name">{{ t('projects.name') }}</Label>
            <Input id="agent-name" v-model="agentName" class="mt-1" required />
          </div>
          <div>
            <Label for="agent-kind">{{ t('project-settings.kind') }}</Label>
            <Select id="agent-kind" v-model="agentKind" class="mt-1">
              <option value="claude">{{ t('agentKind.claude') }}</option>
              <option value="codex">{{ t('agentKind.codex') }}</option>
              <option value="other">{{ t('agentKind.other') }}</option>
            </Select>
          </div>
          <div>
            <Label for="agent-role">{{ t('project-settings.role') }}</Label>
            <Select id="agent-role" v-model="agentRole" class="mt-1">
              <option value="developer">{{ t('role.developer') }}</option>
              <option value="tester">{{ t('role.tester') }}</option>
              <option value="manager">{{ t('role.manager') }}</option>
              <option value="guest">{{ t('role.guest') }}</option>
            </Select>
          </div>
          <div class="sm:col-span-2">
            <Label for="agent-owner">{{ t('project-settings.agentOwner') }}</Label>
            <Select id="agent-owner" v-model="agentOwner" class="mt-1">
              <option value="">{{ t('project-settings.pickOwner') }}</option>
              <option v-for="item in agentOwners" :key="item.id" :value="item.id">
                {{ item.name }}
              </option>
            </Select>
          </div>
          <Button type="submit" :disabled="!agentOwner">{{
            t('project-settings.addAgent')
          }}</Button>
        </form>
        <section class="rounded-lg border bg-white p-4 text-sm">
          <h2 class="text-base font-semibold">{{ t('project-settings.canTitle') }}</h2>
          <ul class="mt-2 list-disc space-y-1 pl-5">
            <li v-for="key in agentCan" :key="key">{{ t(key) }}</li>
          </ul>
          <h2 class="mt-4 text-base font-semibold">{{ t('project-settings.cannotTitle') }}</h2>
          <ul class="mt-2 list-disc space-y-1 pl-5">
            <li v-for="key in agentCannot" :key="key">{{ t(key) }}</li>
          </ul>
          <p class="mt-4 text-muted">{{ t('project-settings.agentScopeNote') }}</p>
        </section>
        <p class="text-sm text-muted">{{ t('project-settings.revokePermanent') }}</p>
        <ul class="divide-y rounded-lg border bg-white">
          <li
            v-for="agent in agents?.items ?? []"
            :key="agent.id"
            class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm"
          >
            <span>
              <span class="block">
                {{ agent.name }} · {{ t(`agentKind.${agent.kind}`) }} ·
                {{ t(`role.${agent.role}`) }}
                <template v-if="agent.ownerName"> · {{ agent.ownerName }}</template>
              </span>
              <span class="text-muted">
                <template v-if="!agent.enabled">{{ t('org-users.disabled') }}</template>
                <template v-else-if="agent.lastUsedAt">
                  {{ t('project-settings.connected') }} ·
                  {{ t('project-settings.lastUsed', { time: usedAt(agent.lastUsedAt) }) }}
                </template>
                <template v-else>{{ t('project-settings.waiting') }}</template>
              </span>
            </span>
            <AgentGrants
              v-if="agent.enabled"
              :key="project + agent.id"
              :readonly="!projectWritable(info?.status)"
              :project="project"
              :agent="agent"
              :manager="manager"
              :admin="admin"
            />
            <Button v-if="writable && agent.enabled" variant="ghost" @click="revoke(agent)">{{
              t('actions.revoke')
            }}</Button>
          </li>
        </ul>
      </div>
      <div v-else-if="tab === 'repo'" class="space-y-4">
        <AsyncState :pending="repoPending" :error="repoError" @retry="refetchRepo()">
          <p v-if="repo && !repo.bound" class="text-sm text-muted">
            {{ t('project-settings.repoEmpty') }}
          </p>
          <form
            v-if="repo && (repo.bound || canEditRepo)"
            class="space-y-4 rounded-lg border border-line bg-white p-5"
            @submit.prevent="saveRepo"
          >
            <Label for="repo-url">{{ t('project-settings.address') }}</Label>
            <Input
              id="repo-url"
              v-model="repoUrl"
              :disabled="!canEditRepo"
              required
              :aria-invalid="fieldMessage(translate, error, 'body.url') ? 'true' : undefined"
            />
            <p v-if="fieldMessage(translate, error, 'body.url')" class="text-sm text-danger">
              {{ fieldMessage(translate, error, 'body.url') }}
            </p>
            <Label for="repo-branch">{{ t('project-settings.branch') }}</Label>
            <Input
              id="repo-branch"
              v-model="repoBranch"
              :disabled="!canEditRepo"
              :aria-invalid="fieldMessage(translate, error, 'body.branch') ? 'true' : undefined"
            />
            <p v-if="fieldMessage(translate, error, 'body.branch')" class="text-sm text-danger">
              {{ fieldMessage(translate, error, 'body.branch') }}
            </p>
            <Label for="repo-dir">{{ t('project-settings.docDir') }}</Label>
            <Input
              id="repo-dir"
              v-model="repoDir"
              :disabled="!canEditRepo"
              :aria-invalid="fieldMessage(translate, error, 'body.docDir') ? 'true' : undefined"
            />
            <p v-if="fieldMessage(translate, error, 'body.docDir')" class="text-sm text-danger">
              {{ fieldMessage(translate, error, 'body.docDir') }}
            </p>
            <Label for="repo-convention">{{ t('project-settings.convention') }}</Label>
            <Select
              id="repo-convention"
              v-model="repoConvention"
              :disabled="!canEditRepo"
              :aria-invalid="fieldMessage(translate, error, 'body.convention') ? 'true' : undefined"
            >
              <option value="zh">{{ t('project-settings.conventionZh') }}</option>
              <option value="en">{{ t('project-settings.conventionEn') }}</option>
            </Select>
            <p v-if="fieldMessage(translate, error, 'body.convention')" class="text-sm text-danger">
              {{ fieldMessage(translate, error, 'body.convention') }}
            </p>
            <Label for="repo-credential">{{ t('project-settings.credential') }}</Label>
            <Input
              id="repo-credential"
              v-model="repoCredential"
              type="password"
              autocomplete="new-password"
              :disabled="!canEditRepo"
              :aria-invalid="fieldMessage(translate, error, 'body.credential') ? 'true' : undefined"
            />
            <p class="text-xs text-muted">
              {{
                repo.credentialSet
                  ? t('project-settings.credentialSet')
                  : t('project-settings.credentialHint')
              }}
            </p>
            <p v-if="fieldMessage(translate, error, 'body.credential')" class="text-sm text-danger">
              {{ fieldMessage(translate, error, 'body.credential') }}
            </p>
            <label v-if="canEditRepo && repo.bound" class="flex items-center gap-2 text-sm">
              <input v-model="rotateWebhook" type="checkbox" name="rotate-webhook" />
              {{ t('project-settings.rotateWebhook') }}
            </label>
            <Button v-if="canEditRepo" type="submit">{{ t('actions.save') }}</Button>
          </form>
          <section v-if="repo?.bound" class="rounded-lg border border-line bg-white p-5">
            <h2 class="text-base font-semibold">{{ t('project-settings.lastSync') }}</h2>
            <p v-if="!repo.lastSync" class="mt-2 text-sm text-muted">
              {{ t('project-settings.neverSynced') }}
            </p>
            <p v-else class="mt-2 text-sm">
              {{ showWhen(repo.lastSync.syncedAt, new Date(), t('time.yesterday')) }}
              ·
              {{ lastSyncResult(repo.lastSync.ok, repo.lastSync.reason) }}
              <template v-if="repo.lastSync.ok">
                · {{ t('project-settings.changed', { count: repo.lastSync.changed }) }} ·
                {{ t('project-settings.lintCount', { count: repo.lastSync.issues }) }}
              </template>
            </p>
            <Button v-if="canSyncRepo" class="mt-3" type="button" @click="syncNow">{{
              t('project-settings.syncNow')
            }}</Button>
            <p class="mt-4 text-xs text-muted">{{ t('project-settings.webhookHint') }}</p>
            <ul class="mt-2 space-y-1 text-sm break-all">
              <li>{{ t('project-settings.webhookGithub') }} {{ repo.webhooks.github }}</li>
              <li>{{ t('project-settings.webhookGitea') }} {{ repo.webhooks.gitea }}</li>
              <li>{{ t('project-settings.webhookGitlab') }} {{ repo.webhooks.gitlab }}</li>
            </ul>
          </section>
        </AsyncState>
      </div>
      <form
        v-else-if="tab === 'methodology'"
        class="space-y-4 rounded-lg border bg-white p-4"
        @submit.prevent="saveMethodology"
      >
        <p class="text-sm text-muted">{{ t('project-settings.methodologyHint') }}</p>
        <label class="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            name="skip-prototype"
            :checked="skipped.includes('prototype')"
            :disabled="!writable"
            @change="toggleSkip('prototype', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('phase.prototype') }}
        </label>
        <label class="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            name="skip-design"
            :checked="skipped.includes('design')"
            :disabled="!writable"
            @change="toggleSkip('design', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('phase.design') }}
        </label>
        <Label for="sprint-days">{{ t('project-settings.sprintDays') }}</Label>
        <Input id="sprint-days" v-model="sprintDays" type="number" min="1" :disabled="!writable" />
        <label class="flex items-center gap-2 text-sm">
          <input v-model="digestEnabled" type="checkbox" name="digest" :disabled="!writable" />
          {{ t('project-settings.digest') }}
        </label>
        <Label for="digest-at">{{ t('project-settings.digestAt') }}</Label>
        <Input id="digest-at" v-model="digestAt" type="time" :disabled="!writable" />
        <Label for="remind-days">{{ t('project-settings.remindDays') }}</Label>
        <Input id="remind-days" v-model="remindDays" type="number" min="0" :disabled="!writable" />
        <Button v-if="writable" type="button" @click="saveMethodology">{{
          t('actions.save')
        }}</Button>
      </form>
    </AsyncState>
    <Dialog :open="tokenOpen" :title="t('project-settings.tokenOnce')" @close="confirmDiscardToken">
      <p data-testid="token-value" class="break-all font-mono text-sm">{{ createdToken }}</p>
      <Button class="mt-3" variant="ghost" type="button" @click="copyText(createdToken, 'token')">{{
        copiedWhat === 'token' ? t('project-settings.copied') : t('project-settings.copy')
      }}</Button>
      <Tabs
        class="mt-4"
        :model-value="guide"
        :tabs="[
          { id: 'claude', label: t('project-settings.guideClaude') },
          { id: 'cursor', label: t('project-settings.guideCursor') },
          { id: 'codex', label: t('project-settings.guideCodex') },
          { id: 'other', label: t('project-settings.guideOther') },
        ]"
        @update:model-value="guide = $event"
      />
      <p class="mt-3 text-sm">{{ guideSteps }}</p>
      <pre class="mt-2 overflow-auto whitespace-pre-wrap text-sm">{{ guideConfig }}</pre>
      <Button class="mt-2" variant="ghost" type="button" @click="copyText(guideConfig, 'config')">{{
        copiedWhat === 'config' ? t('project-settings.copied') : t('project-settings.copyConfig')
      }}</Button>
      <p class="mt-4 text-sm">{{ t('project-settings.firstWords') }}</p>
      <Button
        class="mt-2"
        variant="ghost"
        type="button"
        @click="copyText(translate('project-settings.firstWords'), 'words')"
        >{{
          copiedWhat === 'words' ? t('project-settings.copied') : t('project-settings.copyWords')
        }}</Button
      >
      <template #footer>
        <Button type="button" @click="forgetToken">{{ t('project-settings.savedClose') }}</Button>
      </template>
    </Dialog>
    <Dialog
      :open="webhookOpen"
      :title="t('project-settings.webhookOnce')"
      @close="confirmDiscardWebhook"
    >
      <p data-testid="webhook-secret" class="break-all font-mono text-sm">{{ webhookOnce }}</p>
      <Button
        class="mt-3"
        variant="ghost"
        type="button"
        @click="copyText(webhookOnce, 'webhook')"
        >{{
          copiedWhat === 'webhook' ? t('project-settings.copied') : t('project-settings.copy')
        }}</Button
      >
      <template #footer>
        <Button type="button" @click="forgetWebhook">{{ t('project-settings.savedClose') }}</Button>
      </template>
    </Dialog>
  </SettingsPage>
</template>
