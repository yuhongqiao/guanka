<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import ActorName from '@/components/ActorName.vue'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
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
import { safeHref } from '@/lib/href'

const purposes = ['development', 'test', 'acceptance', 'production'] as const
const results = ['success', 'failed', 'rolled_back'] as const
const kinds = ['password', 'certificate', 'key'] as const
const secretPurposes = ['test', 'production'] as const

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const error = ref<unknown>(null)
const envOpen = ref(false)
const editingId = ref('')
const rowVersion = ref(1)
const credOpen = ref(false)
const credEnv = ref('')
const grantOpen = ref(false)
const grantId = ref('')
const grantIds = ref<string[]>([])
const deployOpen = ref(false)
const revealOpen = ref(false)
const revealedName = ref('')
const revealedSecret = ref('')
const revealedFile = ref('')
const revealedFileName = ref('')

const envForm = reactive({ name: '', purpose: 'test', url: '', note: '', ownerId: '' })
const cred = reactive({
  name: '',
  kind: 'password',
  purpose: 'test',
  allowAi: false,
  secret: '',
  file: '',
  fileName: '',
})
const deploy = reactive({
  environmentId: '',
  version: '',
  commit: '',
  result: 'success',
  note: '',
  deployedAt: '',
  requirements: [] as string[],
})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: environments,
  isPending: envPending,
  error: envError,
  refetch: refetchEnv,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'environments']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/environments', {
        params: { path: { project: project.value } },
      }),
    ),
})
const {
  data: deployments,
  isPending: deployPending,
  error: deployError,
  refetch: refetchDeploy,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'deployments']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/deployments', {
        params: { path: { project: project.value }, query: { limit: '200' } },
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

const pending = computed(() => envPending.value || deployPending.value)
const failed = computed(() => envError.value ?? deployError.value)
const rows = computed(() => environments.value?.items ?? [])
const releases = computed(() => deployments.value?.items ?? [])
const manager = computed(() => projectInfo.value?.myRole === 'manager')
const canDeploy = computed(() => rows.value.some((item) => item.allowedActions.includes('deploy')))
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)
const versionRequirements = computed(() =>
  (requirements.value?.items ?? []).filter((item) => item.version === deploy.version),
)

watch(
  () => cred.purpose,
  (purpose) => {
    if (purpose === 'production') cred.allowAi = false
  },
)
watch(
  () =>
    [
      deployOpen.value,
      deploy.version,
      deploy.environmentId,
      requirements.value?.total ?? 0,
    ] as const,
  ([open, version, environmentId, total], previous) => {
    if (!open) return
    const justOpened = !previous || previous[0] !== true
    const versionChanged = !previous || previous[1] !== version
    const environmentChanged = !previous || previous[2] !== environmentId
    const arrived = (previous?.[3] ?? 0) === 0 && total > 0
    if (justOpened || versionChanged || environmentChanged || arrived)
      deploy.requirements = passedCodes(version)
  },
)

function passedCodes(version: string) {
  if (!version) return []
  const purpose = rows.value.find((item) => item.id === deploy.environmentId)?.purpose
  const phase = purpose === 'production' ? 'testing' : 'development'
  return (requirements.value?.items ?? [])
    .filter((item) => item.version === version)
    .filter((item) => item.phases.some((row) => row.phase === phase && row.status === 'passed'))
    .map((item) => item.code)
}

function named(group: 'purposes' | 'results' | 'kinds' | 'secretPurposes', value?: string) {
  if (!value) return ''
  const known = { purposes, results, kinds, secretPurposes }[group]
  return (known as readonly string[]).includes(value) ? t(`environments.${group}.${value}`) : value
}

function retry() {
  void refetchEnv()
  void refetchDeploy()
}

function openCreate() {
  error.value = null
  editingId.value = ''
  envForm.name = ''
  envForm.purpose = 'test'
  envForm.url = ''
  envForm.note = ''
  envForm.ownerId = ''
  envOpen.value = true
}

function openEdit(item: (typeof rows.value)[number]) {
  error.value = null
  editingId.value = item.id
  rowVersion.value = item.rowVersion
  envForm.name = item.name
  envForm.purpose = item.purpose
  envForm.url = item.url
  envForm.note = item.note
  envForm.ownerId = item.ownerId ?? ''
  envOpen.value = true
}

async function saveEnvironment() {
  error.value = null
  try {
    if (editingId.value) {
      await call(
        api.PATCH('/api/projects/{project}/environments/{environmentId}', {
          params: { path: { project: project.value, environmentId: editingId.value } },
          body: {
            name: envForm.name,
            purpose: envForm.purpose,
            url: envForm.url,
            note: envForm.note,
            ownerId: envForm.ownerId,
            rowVersion: rowVersion.value,
          },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/environments', {
          params: { path: { project: project.value } },
          body: {
            name: envForm.name,
            purpose: envForm.purpose,
            url: envForm.url,
            note: envForm.note,
            ...(envForm.ownerId ? { ownerId: envForm.ownerId } : {}),
          },
        }),
      )
    }
    const wasEdit = editingId.value !== ''
    envOpen.value = false
    succeeded(wasEdit ? translate('actions.saved') : translate('environments.created'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function openCredential(environmentId: string) {
  error.value = null
  credEnv.value = environmentId
  cred.name = ''
  cred.kind = 'password'
  cred.purpose = 'test'
  cred.allowAi = false
  cred.secret = ''
  cred.file = ''
  cred.fileName = ''
  credOpen.value = true
}

function closeCredential() {
  cred.secret = ''
  cred.file = ''
  cred.fileName = ''
  credOpen.value = false
}

function onFile(event: Event) {
  const input = event.target
  if (!(input instanceof HTMLInputElement) || !input.files?.[0]) {
    cred.file = ''
    cred.fileName = ''
    return
  }
  const file = input.files[0]
  const reader = new FileReader()
  reader.onload = () => {
    const text = typeof reader.result === 'string' ? reader.result : ''
    const comma = text.indexOf(',')
    cred.file = comma >= 0 ? text.slice(comma + 1) : ''
    cred.fileName = file.name
    cred.secret = ''
  }
  reader.readAsDataURL(file)
}

async function createCredential() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/credentials', {
        params: { path: { project: project.value } },
        body: {
          name: cred.name,
          kind: cred.kind,
          purpose: cred.purpose,
          environmentId: credEnv.value,
          allowAi: cred.purpose === 'test' && cred.allowAi,
          ...(cred.file ? { file: cred.file, fileName: cred.fileName } : { secret: cred.secret }),
        },
      }),
    )
    closeCredential()
    succeeded(translate('environments.credentialCreated'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function openGrant(item: (typeof rows.value)[number]['credentials'][number]) {
  error.value = null
  grantId.value = item.id
  grantIds.value = item.grants.map((grant) => grant.userId)
  grantOpen.value = true
}

function toggleGrant(id: string | undefined) {
  if (!id) return
  grantIds.value = grantIds.value.includes(id)
    ? grantIds.value.filter((item) => item !== id)
    : [...grantIds.value, id]
}

async function saveGrants() {
  error.value = null
  try {
    await call(
      api.PUT('/api/projects/{project}/credentials/{credentialId}/grants', {
        params: { path: { project: project.value, credentialId: grantId.value } },
        body: { userIds: grantIds.value },
      }),
    )
    grantOpen.value = false
    succeeded(translate('environments.granted'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}

function closeReveal() {
  revealedName.value = ''
  revealedSecret.value = ''
  revealedFile.value = ''
  revealedFileName.value = ''
  revealOpen.value = false
}

async function reveal(id: string, envName: string, secretName: string) {
  const ok = await confirm({
    title: String(t('environments.confirmTitle', { env: envName, name: secretName })),
    body: String(t('environments.confirmBody')),
    action: String(t('environments.reveal')),
  })
  if (!ok) return
  error.value = null
  try {
    const shown = await call(
      api.POST('/api/projects/{project}/credentials/{credentialId}/reveal', {
        params: { path: { project: project.value, credentialId: id } },
      }),
    )
    revealedName.value = shown.name
    revealedSecret.value = shown.secret ?? ''
    revealedFile.value = shown.file ?? ''
    revealedFileName.value = shown.fileName ?? ''
    revealOpen.value = true
    succeeded(String(t('done.shown')))
  } catch (err) {
    error.value = err
  }
}

function downloadRevealed() {
  try {
    const binary = atob(revealedFile.value)
    const bytes = new Uint8Array(binary.length)
    for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index)
    const url = URL.createObjectURL(new Blob([bytes]))
    const link = document.createElement('a')
    link.href = url
    link.download = revealedFileName.value || 'credential'
    link.click()
    URL.revokeObjectURL(url)
  } catch {
    error.value = new Error('download')
  }
}

function openDeploy() {
  error.value = null
  deploy.environmentId = rows.value[0]?.id ?? ''
  deploy.version = versions.value?.items[0]?.code ?? ''
  deploy.commit = ''
  deploy.result = 'success'
  deploy.note = ''
  deploy.deployedAt = ''
  deployOpen.value = true
}

function toggleCode(code: string) {
  deploy.requirements = deploy.requirements.includes(code)
    ? deploy.requirements.filter((item) => item !== code)
    : [...deploy.requirements, code]
}

async function recordDeployment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/deployments', {
        params: { path: { project: project.value } },
        body: {
          environmentId: deploy.environmentId,
          commit: deploy.commit,
          result: deploy.result,
          requirements: [...deploy.requirements],
          ...(deploy.version ? { version: deploy.version } : {}),
          ...(deploy.note ? { note: deploy.note } : {}),
          ...(deploy.deployedAt ? { deployedAt: deploy.deployedAt } : {}),
        },
      }),
    )
    deployOpen.value = false
    succeeded(translate('environments.recorded'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <div>
    <header class="mb-4 flex items-center justify-between gap-3">
      <h1 class="text-xl font-semibold text-ink">{{ t('environments.title') }}</h1>
      <div class="flex gap-2">
        <Button v-if="canDeploy" data-testid="env-deploy" @click="openDeploy">{{
          t('environments.record')
        }}</Button>
        <Button v-if="manager" variant="ghost" data-testid="env-create" @click="openCreate">{{
          t('environments.create')
        }}</Button>
      </div>
    </header>
    <AsyncState :pending="pending" :error="failed" @retry="retry">
      <EmptyState v-if="rows.length === 0">
        <p>{{ t('environments.empty') }}</p>
        <Button v-if="manager" data-testid="env-create-empty" @click="openCreate">{{
          t('environments.create')
        }}</Button>
      </EmptyState>
      <div v-else class="grid gap-4 md:grid-cols-2">
        <article
          v-for="env in rows"
          :key="env.id"
          class="rounded-lg border border-line bg-white p-5"
          data-testid="env-card"
        >
          <div class="flex items-start justify-between gap-3">
            <div>
              <h2 class="font-medium">{{ env.name }}</h2>
              <p class="text-sm text-muted">{{ named('purposes', env.purpose) }}</p>
            </div>
            <Button
              v-if="env.allowedActions.includes('edit')"
              variant="ghost"
              data-testid="env-edit"
              @click="openEdit(env)"
              >{{ t('environments.edit') }}</Button
            >
          </div>
          <p class="mt-3 text-sm">
            <a v-if="safeHref(env.url)" :href="safeHref(env.url)" data-testid="env-url">{{
              env.url
            }}</a>
            <span v-else>{{ env.url || t('states.none') }}</span>
          </p>
          <p class="mt-2 text-sm text-muted">
            {{ t('environments.current') }}
            {{ env.deployedVersion || t('states.none') }}
            <span v-if="env.deployedCommit">{{ env.deployedCommit }}</span>
          </p>
          <p class="text-sm text-muted">
            {{ t('environments.last') }}
            <template v-if="env.lastDeployedAt">
              {{ showWhen(env.lastDeployedAt, new Date(), t('time.yesterday')) }}
              {{ named('results', env.lastResult) }}
            </template>
            <template v-else>{{ t('states.none') }}</template>
          </p>
          <p class="text-sm text-muted">
            {{ t('environments.owner') }} {{ env.ownerName || t('states.none') }}
          </p>
          <section class="mt-4 border-t border-line pt-3">
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-sm font-medium">{{ t('environments.credentials') }}</h3>
              <Button
                v-if="env.allowedActions.includes('credential')"
                variant="ghost"
                data-testid="env-credential"
                @click="openCredential(env.id)"
                >{{ t('environments.createCredential') }}</Button
              >
            </div>
            <p v-if="env.credentials.length === 0" class="mt-2 text-sm text-muted">
              {{ t('environments.credentialsEmpty') }}
            </p>
            <ul v-else class="mt-2 space-y-2 text-sm">
              <li v-for="secret in env.credentials" :key="secret.id">
                <p>
                  {{ secret.name }} · {{ named('kinds', secret.kind) }} ·
                  {{ named('secretPurposes', secret.purpose) }} ·
                  {{ secret.allowAi ? t('environments.allowAi') : t('environments.noAi') }}
                </p>
                <p class="text-muted">
                  {{ t('environments.set') }}
                  <span v-if="secret.fileName">{{ secret.fileName }}</span>
                </p>
                <div class="mt-1 flex gap-2">
                  <Button
                    v-if="secret.allowedActions.includes('reveal')"
                    variant="ghost"
                    data-testid="env-reveal"
                    @click="reveal(secret.id, env.name, secret.name)"
                    >{{ t('environments.reveal') }}</Button
                  >
                  <Button
                    v-if="secret.allowedActions.includes('grant')"
                    variant="ghost"
                    data-testid="env-grant"
                    @click="openGrant(secret)"
                    >{{ t('environments.grant') }}</Button
                  >
                </div>
              </li>
            </ul>
          </section>
        </article>
      </div>
      <section class="mt-8" data-testid="env-releases">
        <h2 class="font-medium">{{ t('environments.releases') }}</h2>
        <p v-if="releases.length === 0" class="mt-2 text-sm text-muted">
          {{ t('environments.releasesEmpty') }}
        </p>
        <table v-else class="mt-2 w-full text-sm">
          <thead>
            <tr class="border-b text-left text-muted">
              <th class="p-2 font-medium">{{ t('environments.time') }}</th>
              <th class="p-2 font-medium">{{ t('environments.environment') }}</th>
              <th class="p-2 font-medium">{{ t('environments.version') }}</th>
              <th class="p-2 font-medium">{{ t('environments.commit') }}</th>
              <th class="p-2 font-medium">{{ t('environments.actor') }}</th>
              <th class="p-2 font-medium">{{ t('environments.result') }}</th>
              <th class="p-2 font-medium">{{ t('environments.requirements') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in releases" :key="row.id" class="border-b">
              <td class="p-2">{{ showWhen(row.deployedAt, new Date(), t('time.yesterday')) }}</td>
              <td class="p-2">{{ row.environment }}</td>
              <td class="p-2">{{ row.version || t('states.none') }}</td>
              <td class="p-2">{{ row.commit }}</td>
              <td class="p-2">
                <ActorName :name="row.actorName ?? ''" :kind="row.actorKind" />
              </td>
              <td class="p-2">{{ named('results', row.result) }}</td>
              <td class="p-2">
                <RouterLink
                  v-for="item in row.requirements"
                  :key="item.code"
                  class="mr-2 underline"
                  :to="`/projects/${project}/requirements/${item.code}`"
                  >{{ item.code }}</RouterLink
                >
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </AsyncState>

    <Sheet
      :open="envOpen"
      :title="editingId ? t('environments.edit') : t('environments.create')"
      @close="envOpen = false"
    >
      <form
        id="env-form"
        class="grid gap-3"
        data-testid="env-form"
        @submit.prevent="saveEnvironment"
      >
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Label for="env-name">{{ t('environments.name') }}</Label>
        <Input id="env-name" v-model="envForm.name" required data-testid="env-name" />
        <Label for="env-purpose">{{ t('environments.purpose') }}</Label>
        <Select id="env-purpose" v-model="envForm.purpose">
          <option v-for="item in purposes" :key="item" :value="item">
            {{ named('purposes', item) }}
          </option>
        </Select>
        <Label for="env-url">{{ t('environments.url') }}</Label>
        <Input id="env-url" v-model="envForm.url" data-testid="env-url-input" />
        <p class="text-xs text-muted">{{ t('environments.urlHint') }}</p>
        <Label for="env-note">{{ t('environments.note') }}</Label>
        <Textarea id="env-note" v-model="envForm.note" rows="3" />
        <p class="text-xs text-muted">{{ t('environments.noteHint') }}</p>
        <Label for="env-owner">{{ t('environments.owner') }}</Label>
        <Select id="env-owner" v-model="envForm.ownerId">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="person in people" :key="person.id" :value="person.userId">
            {{ person.name }}
          </option>
        </Select>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="envOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="env-form">{{
          editingId ? t('actions.save') : t('environments.create')
        }}</Button>
      </template>
    </Sheet>

    <Sheet :open="credOpen" :title="t('environments.createCredential')" @close="closeCredential">
      <form
        id="cred-form"
        class="grid gap-3"
        data-testid="cred-form"
        @submit.prevent="createCredential"
      >
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Label for="cred-name">{{ t('environments.name') }}</Label>
        <Input id="cred-name" v-model="cred.name" required data-testid="cred-name" />
        <Label for="cred-kind">{{ t('environments.kind') }}</Label>
        <Select id="cred-kind" v-model="cred.kind">
          <option v-for="item in kinds" :key="item" :value="item">
            {{ named('kinds', item) }}
          </option>
        </Select>
        <Label for="cred-purpose">{{ t('environments.secretPurpose') }}</Label>
        <Select id="cred-purpose" v-model="cred.purpose" data-testid="cred-purpose">
          <option v-for="item in secretPurposes" :key="item" :value="item">
            {{ named('secretPurposes', item) }}
          </option>
        </Select>
        <label class="flex items-center gap-2 text-sm">
          <input
            v-model="cred.allowAi"
            type="checkbox"
            data-testid="cred-ai"
            :disabled="cred.purpose === 'production'"
          />
          {{ t('environments.allowAi') }}
        </label>
        <Label for="cred-secret">{{ t('environments.secret') }}</Label>
        <Textarea
          id="cred-secret"
          v-model="cred.secret"
          rows="3"
          autocomplete="off"
          data-testid="cred-secret"
          @input="cred.file = ''"
        />
        <p class="text-xs text-muted">{{ t('environments.secretHint') }}</p>
        <Label for="cred-file">{{ t('environments.file') }}</Label>
        <input id="cred-file" type="file" data-testid="cred-file" @change="onFile" />
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="closeCredential">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="cred-form">{{ t('environments.createCredential') }}</Button>
      </template>
    </Sheet>

    <Sheet :open="grantOpen" :title="t('environments.grant')" @close="grantOpen = false">
      <form
        id="grant-form"
        class="grid gap-3"
        data-testid="grant-form"
        @submit.prevent="saveGrants"
      >
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <label v-for="person in people" :key="person.id" class="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            :data-testid="`grant-${person.userId}`"
            :checked="person.userId ? grantIds.includes(person.userId) : false"
            @change="toggleGrant(person.userId)"
          />
          {{ person.name }}
        </label>
        <p v-if="people.length === 0" class="text-sm text-muted">{{ t('states.none') }}</p>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="grantOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="grant-form">{{ t('environments.grant') }}</Button>
      </template>
    </Sheet>

    <Sheet :open="deployOpen" :title="t('environments.record')" @close="deployOpen = false">
      <form
        id="deploy-form"
        class="grid gap-3"
        data-testid="deploy-form"
        @submit.prevent="recordDeployment"
      >
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Label for="deploy-env">{{ t('environments.environment') }}</Label>
        <Select id="deploy-env" v-model="deploy.environmentId" data-testid="deploy-env">
          <option v-for="env in rows" :key="env.id" :value="env.id">{{ env.name }}</option>
        </Select>
        <Label for="deploy-version">{{ t('environments.version') }}</Label>
        <Select id="deploy-version" v-model="deploy.version" data-testid="deploy-version">
          <option value="">{{ t('states.notSet') }}</option>
          <option v-for="item in versions?.items ?? []" :key="item.id" :value="item.code">
            {{ item.code }}
          </option>
        </Select>
        <Label for="deploy-commit">{{ t('environments.commit') }}</Label>
        <Input id="deploy-commit" v-model="deploy.commit" required data-testid="deploy-commit" />
        <Label for="deploy-at">{{ t('environments.when') }}</Label>
        <Input
          id="deploy-at"
          v-model="deploy.deployedAt"
          type="datetime-local"
          data-testid="deploy-at"
        />
        <p class="text-xs text-muted">{{ t('environments.whenHint') }}</p>
        <Label for="deploy-result">{{ t('environments.result') }}</Label>
        <Select id="deploy-result" v-model="deploy.result">
          <option v-for="item in results" :key="item" :value="item">
            {{ named('results', item) }}
          </option>
        </Select>
        <p class="text-sm font-medium">{{ t('environments.requirements') }}</p>
        <p class="text-xs text-muted">{{ t('environments.requirementsHint') }}</p>
        <label
          v-for="item in versionRequirements"
          :key="item.code"
          class="flex items-center gap-2 text-sm"
        >
          <input
            type="checkbox"
            :data-testid="`deploy-req-${item.code}`"
            :checked="deploy.requirements.includes(item.code)"
            @change="toggleCode(item.code)"
          />
          {{ item.code }} {{ item.name }}
        </label>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="deployOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="deploy-form">{{ t('environments.record') }}</Button>
      </template>
    </Sheet>

    <Dialog :open="revealOpen" :title="t('environments.revealed')" @close="closeReveal">
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <p class="text-sm">{{ revealedName }}</p>
      <pre
        v-if="revealedSecret"
        class="mt-3 whitespace-pre-wrap font-mono text-sm"
        data-testid="env-secret"
        >{{ revealedSecret }}</pre>
      <p v-else-if="revealedFileName" class="mt-3 text-sm">{{ revealedFileName }}</p>
      <template #footer>
        <Button type="button" variant="ghost" data-testid="env-reveal-close" @click="closeReveal">{{
          t('actions.close')
        }}</Button>
        <Button v-if="revealedFile" type="button" @click="downloadRevealed">{{
          t('environments.download')
        }}</Button>
      </template>
    </Dialog>
  </div>
</template>
