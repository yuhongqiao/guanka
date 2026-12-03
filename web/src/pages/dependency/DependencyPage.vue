<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { confirm } from '@/lib/confirm'
import { errorText } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canAttach } from '@/lib/phases'

const kinds = ['payment', 'invoice', 'hardware', 'system', 'data', 'other'] as const
const openStatuses = ['waiting', 'received', 'developing', 'integrating'] as const
const statuses = [...openStatuses, 'done', 'wont'] as const
const route = useRoute()
const { t, locale } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const dependencyId = computed(() => String(route.params.dependencyId ?? ''))
const error = ref<unknown>(null)
const showEdit = ref(false)
const showDone = ref(false)
const showSkip = ref(false)
const showBlocker = ref(false)
const verifyNote = ref('')
const skipReason = ref('')
const comment = ref('')
const revealOpen = ref(false)
const revealed = ref('')
const blockerSummary = ref('')
const blockerWaiting = ref('')
const pendingClear = ref<
  { id: string; summary: string; requirements?: { code: string; name: string }[] }[]
>([])
const picked = ref<string[]>([])
const form = reactive({
  name: '',
  party: '',
  contact: '',
  kind: 'payment',
  status: 'waiting',
  ownerId: '',
  needed: '',
  progress: '',
  agreedOn: '',
  rowVersion: 1,
})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: item,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'dependencies', dependencyId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/dependencies/{dependencyId}', {
        params: { path: { project: project.value, dependencyId: dependencyId.value } },
      }),
    ),
})
const { data: comments } = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'comments',
    'dependency',
    dependencyId.value,
  ]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/comments', {
        params: {
          path: { project: project.value },
          query: { target: `dependency:${dependencyId.value}` },
        },
      }),
    ),
})
const { data: requirements } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirements', 'picker']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: { path: { project: project.value } },
      }),
    ),
})
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const allows = (action: string) => item.value?.allowedActions.includes(action) ?? false
function listSep() {
  return String(locale.value).startsWith('en') ? ', ' : '、'
}

const clearTitleText = computed(() =>
  String(
    t('dependency.clearTitle', {
      title: pendingClear.value.map((row) => row.summary).join(listSep()),
    }),
  ),
)
const clearBodyText = computed(() => {
  const seen = new Set<string>()
  const codes: string[] = []
  for (const row of pendingClear.value) {
    for (const req of row.requirements ?? []) {
      if (!req.code || seen.has(req.code)) continue
      seen.add(req.code)
      codes.push(req.code)
    }
  }
  if (codes.length === 0) return String(t('dependency.clearBodyPlain'))
  return String(t('dependency.clearBody', { codes: codes.join(listSep()) }))
})
const statusEditable = computed(() =>
  openStatuses.includes(form.status as (typeof openStatuses)[number]),
)
const canComment = computed(() => canAttach(projectInfo.value?.myRole))
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)

watch(item, (value) => {
  if (!value || showEdit.value) return
  fillForm(value)
})

function fillForm(value: NonNullable<typeof item.value>) {
  form.name = value.name
  form.party = value.party
  form.contact = value.contact
  form.kind = value.kind
  form.status = value.status
  form.ownerId = value.ownerId ?? ''
  form.needed = value.needed
  form.progress = value.progress
  form.agreedOn = value.agreedOn ?? ''
  form.rowVersion = value.rowVersion
  picked.value = value.requirements.map((link) => link.code)
}

function kindLabel(value: string) {
  return kinds.includes(value as (typeof kinds)[number])
    ? t(`dependencies.kindValue.${value}`)
    : value
}

function statusLabel(value: string) {
  return statuses.includes(value as (typeof statuses)[number])
    ? t(`dependencies.statusValue.${value}`)
    : value
}

function toggleCode(code: string) {
  picked.value = picked.value.includes(code)
    ? picked.value.filter((entry) => entry !== code)
    : [...picked.value, code]
}

function openEdit() {
  if (!item.value) return
  error.value = null
  fillForm(item.value)
  showEdit.value = true
}

async function refresh() {
  await invalidateProject(project.value)
  await refetch()
}

function closeReveal() {
  revealed.value = ''
  revealOpen.value = false
}

async function revealSecret(id: string) {
  const secret = item.value?.credentials.find((entry) => entry.id === id)
  const ok = await confirm({
    title: String(
      t('dependency.confirmTitle', { dep: item.value?.name ?? '', name: secret?.name ?? '' }),
    ),
    body: String(t('dependency.confirmBody')),
    action: String(t('dependency.reveal')),
  })
  if (!ok) return
  error.value = null
  try {
    const shown = await call(
      api.POST('/api/projects/{project}/credentials/{credentialId}/reveal', {
        params: { path: { project: project.value, credentialId: id } },
      }),
    )
    revealed.value = shown.secret ?? shown.fileName ?? ''
    revealOpen.value = true
    succeeded(String(t('done.shown')))
  } catch (err) {
    error.value = err
  }
}

function arrived(status: string) {
  return status === 'received' || status === 'done'
}

function askClear(
  previous: string,
  saved: {
    status: string
    blockers?: {
      id: string
      summary: string
      status: string
      requirements?: { code: string; name: string }[]
    }[]
  },
) {
  if (!arrived(saved.status) || arrived(previous)) return
  const open = (saved.blockers ?? []).filter((row) => row.status === 'open')
  if (open.length === 0) return
  pendingClear.value = open.map((row) => ({
    id: row.id,
    summary: row.summary,
    requirements: row.requirements,
  }))
}

function leaveBlockers() {
  pendingClear.value = []
}

async function clearBlockers(ids: string[]) {
  for (const id of ids) {
    await call(
      api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
        params: { path: { project: project.value, blockerId: id } },
      }),
    )
  }
}

async function clearTogether() {
  error.value = null
  const ids = pendingClear.value.map((row) => row.id)
  try {
    await clearBlockers(ids)
    pendingClear.value = []
    succeeded(String(t('blockers.cleared')))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function clearOne(id: string) {
  error.value = null
  try {
    await clearBlockers([id])
    succeeded(String(t('blockers.cleared')))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function save() {
  if (!item.value) return
  error.value = null
  const previous = item.value.status
  try {
    const saved = await call(
      api.PATCH('/api/projects/{project}/dependencies/{dependencyId}', {
        params: { path: { project: project.value, dependencyId: dependencyId.value } },
        body: {
          name: form.name,
          party: form.party,
          contact: form.contact,
          kind: form.kind,
          ...(openStatuses.includes(form.status as (typeof openStatuses)[number])
            ? { status: form.status }
            : {}),
          ownerId: form.ownerId,
          needed: form.needed,
          progress: form.progress,
          agreedOn: form.agreedOn,
          requirements: picked.value,
          rowVersion: item.value.rowVersion,
        },
      }),
    )
    showEdit.value = false
    succeeded(String(t('actions.saved')))
    askClear(previous, saved)
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function markReceived() {
  if (!item.value || item.value.status !== 'waiting') return
  error.value = null
  const previous = item.value.status
  try {
    const saved = await call(
      api.PATCH('/api/projects/{project}/dependencies/{dependencyId}', {
        params: { path: { project: project.value, dependencyId: dependencyId.value } },
        body: { status: 'received', rowVersion: item.value.rowVersion },
      }),
    )
    succeeded(String(t('dependency.receivedDone')))
    askClear(previous, saved)
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function markDone() {
  if (!item.value) return
  error.value = null
  const previous = item.value.status
  try {
    const saved = await call(
      api.PATCH('/api/projects/{project}/dependencies/{dependencyId}', {
        params: { path: { project: project.value, dependencyId: dependencyId.value } },
        body: { status: 'done', verifyNote: verifyNote.value, rowVersion: item.value.rowVersion },
      }),
    )
    showDone.value = false
    verifyNote.value = ''
    succeeded(String(t('dependency.done')))
    askClear(previous, saved)
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function markSkipped() {
  if (!item.value) return
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/dependencies/{dependencyId}', {
        params: { path: { project: project.value, dependencyId: dependencyId.value } },
        body: { status: 'wont', skipReason: skipReason.value, rowVersion: item.value.rowVersion },
      }),
    )
    showSkip.value = false
    skipReason.value = ''
    succeeded(String(t('dependency.skipped')))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function sendComment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/comments', {
        params: { path: { project: project.value } },
        body: { target: `dependency:${dependencyId.value}`, body: comment.value },
      }),
    )
    comment.value = ''
    succeeded(String(t('done.commented')))
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function reportBlocker() {
  if (!item.value) return
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/blockers', {
        params: { path: { project: project.value } },
        body: {
          summary: blockerSummary.value,
          ...(blockerWaiting.value ? { waitingOn: blockerWaiting.value } : {}),
          requirements: item.value.requirements.map((link) => link.code),
          dependencyId: item.value.id,
        },
      }),
    )
    showBlocker.value = false
    blockerSummary.value = ''
    succeeded(String(t('blockers.reported')))
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <DetailPage
      v-if="item"
      :crumbs="[
        { label: t('nav.dependencies'), to: `/projects/${project}/dependencies` },
        { label: item.name },
      ]"
    >
      <template #title>
        <h1 class="text-xl font-semibold">{{ item.name }}</h1>
      </template>
      <template #actions>
        <Button v-if="allows('edit')" variant="ghost" @click="openEdit">{{
          t('dependency.edit')
        }}</Button>
        <Button
          v-if="allows('edit')"
          variant="ghost"
          data-testid="dep-blocker"
          @click="showBlocker = true"
        >
          {{ t('dependency.blocker') }}
        </Button>
        <Button
          v-if="item.status === 'waiting' && allows('edit')"
          data-testid="dep-received"
          @click="markReceived"
          >{{ t('dependency.received') }}</Button
        >
        <Button
          v-if="allows('complete')"
          data-testid="dep-done"
          :variant="item.status === 'waiting' ? 'ghost' : 'primary'"
          @click="showDone = true"
          >{{ t('dependency.done') }}</Button
        >
        <Button
          v-if="allows('skip')"
          variant="ghost"
          data-testid="dep-skip"
          @click="showSkip = true"
        >
          {{ t('dependency.skip') }}
        </Button>
      </template>
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <div class="space-y-4">
        <section>
          <h2 class="text-base font-semibold">{{ t('dependency.needed') }}</h2>
          <p class="mt-2 whitespace-pre-wrap text-sm leading-relaxed">{{ item.needed || '—' }}</p>
        </section>
        <section>
          <h2 class="text-base font-semibold">{{ t('dependency.progress') }}</h2>
          <p class="mt-2 whitespace-pre-wrap text-sm leading-relaxed">{{ item.progress || '—' }}</p>
        </section>
        <AttachmentList :project="project" object-type="dependency" :object-id="item.id" />
        <section>
          <h2 class="text-base font-semibold">{{ t('dependency.record') }}</h2>
          <ul class="mt-2 space-y-2">
            <li
              v-for="note in comments?.items ?? []"
              :key="note.id"
              class="rounded-lg border border-line p-3"
            >
              <p class="text-sm font-medium">{{ note.authorName }}</p>
              <p class="whitespace-pre-wrap text-sm leading-relaxed">{{ note.body }}</p>
            </li>
          </ul>
          <form v-if="canComment" class="mt-3 grid gap-2" @submit.prevent="sendComment">
            <Label for="dep-comment">{{ t('dependency.comment') }}</Label>
            <textarea
              id="dep-comment"
              v-model="comment"
              rows="3"
              required
              data-testid="dep-comment"
              class="w-full rounded-lg border border-line px-3 py-2 text-sm"
            />
            <Button type="submit">{{ t('dependency.send') }}</Button>
          </form>
        </section>
      </div>
      <template #aside>
        <dl class="space-y-3 py-3 text-sm">
          <div>
            <dt class="text-muted">{{ t('dependency.party') }}</dt>
            <dd>{{ item.party }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.contact') }}</dt>
            <dd>{{ item.contact || '—' }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.kind') }}</dt>
            <dd>{{ kindLabel(item.kind) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.status') }}</dt>
            <dd>{{ statusLabel(item.status) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependencies.agreed') }}</dt>
            <dd>
              {{ item.agreedOn || '—' }}
              <span v-if="item.overdue" class="text-danger" data-testid="dep-overdue">
                {{ t('dependencies.overdue', { count: item.overdueDays }) }}
              </span>
            </dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.owner') }}</dt>
            <dd>{{ item.ownerName || '—' }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.requirements') }}</dt>
            <dd>
              <p v-for="link in item.requirements" :key="link.code">
                <RouterLink :to="`/projects/${project}/requirements/${link.code}`"
                  >{{ link.code }} {{ link.name }}</RouterLink
                >
              </p>
              <span v-if="item.requirements.length === 0">—</span>
            </dd>
          </div>
          <div v-if="(item.blockers ?? []).length > 0" data-testid="dep-blockers">
            <dt class="text-muted">{{ t('dependency.blockers') }}</dt>
            <dd>
              <p v-for="blocker in item.blockers" :key="blocker.id" class="mt-1">
                {{ blocker.summary }}
                {{
                  blocker.status === 'open'
                    ? t('dependency.blockerOpen')
                    : t('dependency.blockerCleared')
                }}
                <template v-for="link in blocker.requirements" :key="link.code">
                  <RouterLink :to="`/projects/${project}/requirements/${link.code}`"
                    >{{ link.code }} {{ link.name }}</RouterLink
                  >
                </template>
                <Button
                  v-if="blocker.status === 'open'"
                  variant="ghost"
                  type="button"
                  @click="clearOne(blocker.id)"
                  >{{ t('blockers.clear') }}</Button
                >
              </p>
            </dd>
          </div>
          <div v-if="item.verifyNote">
            <dt class="text-muted">{{ t('dependency.verify') }}</dt>
            <dd class="whitespace-pre-wrap">{{ item.verifyNote }}</dd>
          </div>
          <div v-if="item.skipReason">
            <dt class="text-muted">{{ t('dependency.reason') }}</dt>
            <dd class="whitespace-pre-wrap">{{ item.skipReason }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.updated') }}</dt>
            <dd>{{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}</dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('dependency.credentials') }}</dt>
            <dd>
              <p v-if="item.credentials.length === 0" class="text-muted">
                {{ t('dependency.credentialsEmpty') }}
              </p>
              <p
                v-for="secret in item.credentials"
                :key="secret.id"
                class="flex items-center gap-2"
              >
                <span>{{ secret.name }}</span>
                <Button
                  v-if="secret.allowedActions?.includes('reveal')"
                  variant="ghost"
                  type="button"
                  data-testid="dep-reveal"
                  @click="revealSecret(secret.id)"
                  >{{ t('dependency.reveal') }}</Button
                >
              </p>
            </dd>
          </div>
        </dl>
      </template>
    </DetailPage>
  </AsyncState>

  <Sheet :open="showEdit" :title="t('dependency.edit')" @close="showEdit = false">
    <form
      id="edit-dependency"
      class="grid gap-4"
      data-testid="dep-edit-form"
      @submit.prevent="save"
    >
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <Label for="dep-name">{{ t('dependencies.name') }}</Label>
      <Input id="dep-name" v-model="form.name" required data-testid="dep-name" />
      <Label for="dep-party">{{ t('dependency.party') }}</Label>
      <Input id="dep-party" v-model="form.party" required />
      <Label for="dep-contact">{{ t('dependency.contact') }}</Label>
      <Input id="dep-contact" v-model="form.contact" />
      <p class="text-xs text-muted">{{ t('dependency.noPassword') }}</p>
      <Label for="dep-kind">{{ t('dependency.kind') }}</Label>
      <Select id="dep-kind" v-model="form.kind">
        <option v-for="kind in kinds" :key="kind" :value="kind">
          {{ t(`dependencies.kindValue.${kind}`) }}
        </option>
      </Select>
      <template v-if="statusEditable">
        <Label for="dep-status">{{ t('dependency.status') }}</Label>
        <Select id="dep-status" v-model="form.status" data-testid="dep-status">
          <option v-for="status in openStatuses" :key="status" :value="status">
            {{ t(`dependencies.statusValue.${status}`) }}
          </option>
        </Select>
      </template>
      <Label for="dep-agreed">{{ t('dependencies.agreed') }}</Label>
      <Input id="dep-agreed" v-model="form.agreedOn" type="date" data-testid="dep-agreed" />
      <Label for="dep-owner">{{ t('dependency.owner') }}</Label>
      <Select id="dep-owner" v-model="form.ownerId" data-testid="dep-owner">
        <option value="">{{ t('states.notSet') }}</option>
        <option v-for="person in people" :key="person.userId" :value="person.userId">
          {{ person.name }}
        </option>
      </Select>
      <Label for="dep-needed">{{ t('dependency.needed') }}</Label>
      <Textarea id="dep-needed" v-model="form.needed" />
      <Label for="dep-progress">{{ t('dependency.progress') }}</Label>
      <Textarea id="dep-progress" v-model="form.progress" />
      <p class="text-sm font-medium">{{ t('dependency.requirements') }}</p>
      <label v-for="req in requirements?.items ?? []" :key="req.id" class="flex gap-2 text-sm">
        <input
          type="checkbox"
          :checked="picked.includes(req.code)"
          @change="toggleCode(req.code)"
        />
        {{ req.code }} {{ req.name }}
      </label>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showEdit = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-dependency">{{ t('actions.save') }}</Button>
    </template>
  </Sheet>

  <Dialog :open="showDone" :title="t('dependency.done')" @close="showDone = false">
    <form id="dep-done" class="grid gap-3" @submit.prevent="markDone">
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <Label for="dep-verify">{{ t('dependency.verify') }}</Label>
      <Textarea id="dep-verify" v-model="verifyNote" required data-testid="dep-verify" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showDone = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="dep-done">{{ t('dependency.done') }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showSkip" :title="t('dependency.skip')" @close="showSkip = false">
    <form id="dep-skip" class="grid gap-3" @submit.prevent="markSkipped">
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <Label for="dep-reason">{{ t('dependency.reason') }}</Label>
      <Textarea id="dep-reason" v-model="skipReason" required data-testid="dep-reason" />
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showSkip = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="dep-skip">{{ t('dependency.skip') }}</Button>
    </template>
  </Dialog>

  <Dialog :open="pendingClear.length > 0" :title="clearTitleText" @close="leaveBlockers">
    <p data-testid="dep-clear-prompt">{{ clearBodyText }}</p>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <template #footer>
      <Button variant="ghost" type="button" data-testid="dep-clear-later" @click="leaveBlockers">{{
        t('dependency.clearLater')
      }}</Button>
      <Button type="button" data-testid="dep-clear-together" @click="clearTogether">{{
        t('dependency.clearTogether')
      }}</Button>
    </template>
  </Dialog>

  <Dialog :open="showBlocker" :title="t('dependency.blocker')" @close="showBlocker = false">
    <form id="dep-blocker" class="grid gap-3" @submit.prevent="reportBlocker">
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <p v-if="(item?.requirements.length ?? 0) === 0" class="text-sm text-muted">
        {{ t('dependency.noRequirements') }}
      </p>
      <template v-else>
        <Label for="dep-blocker-summary">{{ t('dependency.summary') }}</Label>
        <Input
          id="dep-blocker-summary"
          v-model="blockerSummary"
          required
          data-testid="dep-blocker-summary"
        />
        <Label for="dep-blocker-waiting">{{ t('dependency.waiting') }}</Label>
        <Input id="dep-blocker-waiting" v-model="blockerWaiting" />
      </template>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="showBlocker = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="dep-blocker" :disabled="(item?.requirements.length ?? 0) === 0">{{
        t('dependency.blocker')
      }}</Button>
    </template>
  </Dialog>

  <Dialog :open="revealOpen" :title="t('dependency.reveal')" @close="closeReveal">
    <p class="font-mono text-sm" data-testid="dep-secret">{{ revealed }}</p>
    <template #footer>
      <Button type="button" variant="ghost" @click="closeReveal">{{ t('actions.close') }}</Button>
    </template>
  </Dialog>
</template>
