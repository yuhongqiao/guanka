<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canWork, projectWritable } from '@/lib/phases'

type Requirement = components['schemas']['Requirement']

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const showCreate = ref(false)
const showPlan = ref(false)
const selected = ref<string[]>([])
const target = ref('')
const planReason = ref('')
const dragging = ref('')
const name = ref('')
const priority = ref('medium')
const docPath = ref('')
const ownerId = ref('')
const body = ref('')
const acceptance = ref('')
const points = ref('')
const source = ref('')
const raisedBy = ref('')

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: backlog,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'backlog']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/backlog', { params: { path: { project: project.value } } }),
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

const worker = computed(
  () => projectWritable(projectInfo.value?.status) && canWork(projectInfo.value?.myRole),
)
const openVersions = computed(() =>
  (versions.value?.items ?? []).filter((item) => item.status !== 'closed'),
)
const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const items = computed(() => backlog.value?.items ?? [])
const planNeedsReason = computed(
  () => openVersions.value.find((item) => item.code === target.value)?.requirementPassed === true,
)

function ownerName(id?: string) {
  return humans.value.find((item) => item.userId === id)?.name ?? ''
}

function requirementPhase(item: Requirement) {
  return item.phases.find((phase) => phase.phase === 'requirement')?.status ?? 'not_started'
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

function toggle(code: string, on: boolean) {
  selected.value = on ? [...selected.value, code] : selected.value.filter((item) => item !== code)
}

async function register() {
  error.value = null
  try {
    const created = await call(
      api.POST('/api/projects/{project}/requirements', {
        params: { path: { project: project.value } },
        body: {
          name: name.value,
          priority: priority.value,
          pool: true,
          ...(docPath.value ? { docPath: docPath.value } : {}),
          ...(ownerId.value ? { ownerId: ownerId.value } : {}),
          ...(body.value ? { body: body.value } : {}),
          ...(acceptance.value ? { acceptance: acceptance.value } : {}),
          ...(source.value ? { source: source.value } : {}),
          ...(raisedBy.value ? { raisedBy: raisedBy.value } : {}),
          ...(points.value === '' ? {} : { storyPoints: Number(points.value) }),
        },
      }),
    )
    showCreate.value = false
    succeeded(translate('done.registered', { code: created.code }))
    name.value = ''
    body.value = ''
    acceptance.value = ''
    points.value = ''
    await refresh()
    await router.push(`/projects/${project.value}/requirements/${created.code}`)
  } catch (err) {
    error.value = err
  }
}

function openPlan() {
  planReason.value = ''
  target.value = openVersions.value.length === 1 ? (openVersions.value[0]?.code ?? '') : ''
  showPlan.value = true
}

async function plan() {
  if (planNeedsReason.value && planReason.value.trim() === '') return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/batch-move', {
        params: { path: { project: project.value } },
        body: {
          codes: selected.value,
          version: target.value,
          ...(planNeedsReason.value ? { reason: planReason.value.trim() } : {}),
        },
      }),
    )
    showPlan.value = false
    selected.value = []
    succeeded(translate('backlog.planned'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function rank(code: string, index: number) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/rank', {
        params: { path: { project: project.value, req: code } },
        body: { index },
      }),
    )
    succeeded(translate('done.moved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function drop(index: number) {
  const code = dragging.value
  dragging.value = ''
  if (code) void rank(code, index)
}

async function savePoints(item: Requirement, raw: string) {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: item.code } },
        body: raw === '' ? { clearPoints: true } : { storyPoints: Number(raw) },
      }),
    )
    succeeded(translate('actions.saved'))
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('backlog.title')" :total="backlog?.total">
    <template v-if="worker" #actions>
      <Button @click="showCreate = true">{{ t('board.register') }}</Button>
    </template>
    <template v-if="worker && selected.length" #batch>
      <span class="text-sm">{{ t('nav.selected', { count: selected.length }) }}</span>
      <Button variant="ghost" @click="openPlan">{{ t('backlog.plan') }}</Button>
    </template>
    <Alert v-if="error && !showCreate && !showPlan">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="items.length === 0">
        <p>
          {{ projectWritable(projectInfo?.status) ? t('backlog.empty') : t('backlog.emptyQuiet') }}
        </p>
        <Button v-if="worker" @click="showCreate = true">{{ t('board.register') }}</Button>
      </EmptyState>
      <div v-else class="overflow-x-auto rounded-lg border bg-white">
        <table class="list-table w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="fit p-2"></th>
              <th class="fit p-2">{{ t('backlog.sort') }}</th>
              <th class="fit p-2">{{ t('board.requirement') }}</th>
              <th data-primary class="primary p-2">{{ t('board.name') }}</th>
              <th class="fit p-2">{{ t('priority.label') }}</th>
              <th class="fit p-2">{{ t('requirement.points') }}</th>
              <th class="fit head-wrap p-2">{{ t('backlog.phase') }}</th>
              <th class="fit p-2">{{ t('requirement.owner') }}</th>
              <th class="fit p-2">{{ t('backlog.registered') }}</th>
              <th v-if="worker" class="fit p-2"></th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(item, index) in items"
              :key="item.code"
              class="border-b"
              :class="{ 'is-dragging': dragging === item.code }"
              draggable="true"
              @dragstart="dragging = item.code"
              @dragover.prevent
              @drop="drop(index)"
            >
              <td class="fit p-2">
                <input
                  type="checkbox"
                  :aria-label="item.code"
                  :checked="selected.includes(item.code)"
                  @change="toggle(item.code, ($event.target as HTMLInputElement).checked)"
                />
              </td>
              <td class="fit p-2">{{ index + 1 }}</td>
              <td class="fit p-2">
                <RouterLink
                  class="cell-fit underline"
                  :to="`/projects/${project}/requirements/${item.code}`"
                >
                  {{ item.code }}
                </RouterLink>
              </td>
              <td class="primary p-2">
                <span class="cell-clip" :title="item.name">{{ item.name }}</span>
              </td>
              <td class="fit p-2">{{ t(`priority.${item.priority}`) }}</td>
              <td class="fit p-2">
                <Input
                  v-if="worker"
                  class="w-20"
                  type="number"
                  min="0"
                  step="0.5"
                  :name="`points-${item.code}`"
                  :model-value="item.storyPoints == null ? '' : String(item.storyPoints)"
                  @change="savePoints(item, String(($event.target as HTMLInputElement).value))"
                />
                <span v-else>{{ item.storyPoints ?? t('states.none') }}</span>
              </td>
              <td class="fit p-2">
                <StatusMark
                  :status="requirementPhase(item)"
                  :label="t(`status.${requirementPhase(item)}`)"
                />
              </td>
              <td class="fit p-2">{{ ownerName(item.ownerId) || t('states.none') }}</td>
              <td class="fit p-2">
                {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
              </td>
              <td v-if="worker" class="fit p-2">
                <Button
                  class="cell-fit"
                  variant="ghost"
                  :disabled="index === 0"
                  @click="rank(item.code, index - 1)"
                >
                  {{ t('backlog.rankUp') }}
                </Button>
                <Button
                  class="cell-fit"
                  variant="ghost"
                  :disabled="index === items.length - 1"
                  @click="rank(item.code, index + 1)"
                >
                  {{ t('backlog.rankDown') }}
                </Button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <Dialog :open="showCreate" :title="t('board.register')" @close="showCreate = false">
      <form id="pool-register" class="space-y-3" @submit.prevent="register">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="pool-name">{{ t('board.name') }}</Label>
        <Input id="pool-name" v-model="name" required />
        <Label for="pool-priority">{{ t('priority.label') }}</Label>
        <Select id="pool-priority" v-model="priority">
          <option value="low">{{ t('priority.low') }}</option>
          <option value="medium">{{ t('priority.medium') }}</option>
          <option value="high">{{ t('priority.high') }}</option>
        </Select>
        <Label for="pool-owner">{{ t('requirement.owner') }}</Label>
        <Select id="pool-owner" v-model="ownerId">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="member in humans" :key="member.id" :value="member.userId">
            {{ member.name }}
          </option>
        </Select>
        <Label for="pool-doc">{{ t('requirement.doc') }}</Label>
        <Input id="pool-doc" v-model="docPath" />
        <Label for="pool-body">{{ t('requirement.body') }}</Label>
        <Textarea id="pool-body" v-model="body" rows="4" />
        <Label for="pool-acceptance">{{ t('requirement.acceptance') }}</Label>
        <Textarea
          id="pool-acceptance"
          v-model="acceptance"
          rows="3"
          :placeholder="t('requirement.acceptanceHint')"
        />
        <Label for="pool-points">{{ t('requirement.points') }}</Label>
        <Input id="pool-points" v-model="points" type="number" min="0" step="0.5" />
        <Label for="pool-source">{{ t('requirement.source') }}</Label>
        <Select id="pool-source" v-model="source">
          <option value="">{{ t('states.notSet') }}</option>
          <option value="contract">{{ t('requirement.sourceContract') }}</option>
          <option value="meeting">{{ t('requirement.sourceMeeting') }}</option>
          <option value="chat">{{ t('requirement.sourceChat') }}</option>
          <option value="email">{{ t('requirement.sourceEmail') }}</option>
          <option value="verbal">{{ t('requirement.sourceVerbal') }}</option>
          <option value="other">{{ t('requirement.sourceOther') }}</option>
          <option value="import">{{ t('requirement.sourceImport') }}</option>
        </Select>
        <Label for="pool-raised">{{ t('requirement.raisedBy') }}</Label>
        <Input id="pool-raised" v-model="raisedBy" />
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="showCreate = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="pool-register">{{ t('board.register') }}</Button>
      </template>
    </Dialog>
    <Dialog :open="showPlan" :title="t('backlog.plan')" @close="showPlan = false">
      <form id="pool-plan" class="space-y-3" @submit.prevent="plan">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="pool-version">{{ t('requirements.version') }}</Label>
        <Select id="pool-version" v-model="target" required>
          <option value="" disabled>{{ t('backlog.pickVersion') }}</option>
          <option v-for="item in openVersions" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <template v-if="planNeedsReason">
          <Label for="plan-reason">{{ t('scope.reason') }}</Label>
          <Textarea id="plan-reason" v-model="planReason" rows="2" />
        </template>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="showPlan = false">{{
          t('actions.cancel')
        }}</Button>
        <Button
          type="submit"
          form="pool-plan"
          :disabled="planNeedsReason && planReason.trim() === ''"
          >{{ t('backlog.plan') }}</Button
        >
      </template>
    </Dialog>
  </ListPage>
</template>
