<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { confirm } from '@/lib/confirm'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const kinds = ['password', 'certificate', 'key'] as const
const secretPurposes = ['test', 'production'] as const

export type SecretRow = {
  id: string
  name: string
  kind?: string
  purpose?: string
  allowAi?: boolean
  fileName?: string
  allowedActions?: string[]
  grants?: { userId: string; name: string }[]
}

const props = defineProps<{
  project: string
  parentName: string
  credentials: SecretRow[]
  canCreate: boolean
  emptyText: string
  heading?: string
  /** environment uses the environment confirm title; dependency uses the dependency one. */
  parent: 'environment' | 'dependency'
  environmentId?: string
  dependencyId?: string
  testPrefix?: string
  secretTestId?: string
}>()

const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const prefix = computed(() => props.testPrefix || 'env')
const error = ref<unknown>(null)
const credOpen = ref(false)
const grantOpen = ref(false)
const grantId = ref('')
const grantIds = ref<string[]>([])
const revealOpen = ref(false)
const revealedName = ref('')
const revealedSecret = ref('')
const revealedFile = ref('')
const revealedFileName = ref('')
const cred = reactive({
  name: '',
  kind: 'password',
  purpose: 'test',
  allowAi: false,
  secret: '',
  file: '',
  fileName: '',
})

const { data: members } = useQuery({
  queryKey: computed(() => ['projects', props.project, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: props.project } } }),
    ),
})
const people = computed(() =>
  (members.value?.items ?? []).filter(
    (item) => item.kind === 'human' && item.status === 'active' && item.userId,
  ),
)

function named(group: 'kinds' | 'secretPurposes', value?: string) {
  if (!value) return ''
  const known = group === 'kinds' ? kinds : secretPurposes
  return (known as readonly string[]).includes(value) ? t(`environments.${group}.${value}`) : value
}

function openCredential() {
  error.value = null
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
        params: { path: { project: props.project } },
        body: {
          name: cred.name,
          kind: cred.kind,
          purpose: cred.purpose,
          ...(props.environmentId ? { environmentId: props.environmentId } : {}),
          ...(props.dependencyId ? { dependencyId: props.dependencyId } : {}),
          allowAi: cred.purpose === 'test' && cred.allowAi,
          ...(cred.file ? { file: cred.file, fileName: cred.fileName } : { secret: cred.secret }),
        },
      }),
    )
    closeCredential()
    succeeded(translate('environments.credentialCreated'))
    await invalidateProject(props.project)
  } catch (err) {
    error.value = err
  }
}

function openGrant(item: SecretRow) {
  error.value = null
  grantId.value = item.id
  grantIds.value = (item.grants ?? []).map((grant) => grant.userId)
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
        params: { path: { project: props.project, credentialId: grantId.value } },
        body: { userIds: grantIds.value },
      }),
    )
    grantOpen.value = false
    succeeded(translate('environments.granted'))
    await invalidateProject(props.project)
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

async function reveal(item: SecretRow) {
  const title =
    props.parent === 'dependency'
      ? String(t('dependency.confirmTitle', { dep: props.parentName, name: item.name }))
      : String(t('environments.confirmTitle', { env: props.parentName, name: item.name }))
  const body =
    props.parent === 'dependency'
      ? String(t('dependency.confirmBody'))
      : String(t('environments.confirmBody'))
  const ok = await confirm({
    title,
    body,
    action: String(t('environments.reveal')),
  })
  if (!ok) return
  error.value = null
  try {
    const shown = await call(
      api.POST('/api/projects/{project}/credentials/{credentialId}/reveal', {
        params: { path: { project: props.project, credentialId: item.id } },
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
</script>

<template>
  <div>
    <div class="flex items-center justify-between gap-2">
      <h3 v-if="heading" class="text-sm font-medium">{{ heading }}</h3>
      <span v-else />
      <Button
        v-if="canCreate"
        variant="ghost"
        :data-testid="`${prefix}-credential`"
        @click="openCredential"
        >{{ t('environments.createCredential') }}</Button
      >
    </div>
    <p v-if="credentials.length === 0" class="mt-2 text-sm text-muted">{{ emptyText }}</p>
    <ul v-else class="mt-2 space-y-2 text-sm">
      <li v-for="secret in credentials" :key="secret.id">
        <p>
          {{ secret.name }}
          <template v-if="secret.kind">
            · {{ named('kinds', secret.kind) }} · {{ named('secretPurposes', secret.purpose) }} ·
            {{ secret.allowAi ? t('environments.allowAi') : t('environments.noAi') }}
          </template>
        </p>
        <p v-if="secret.kind" class="text-muted">
          {{ t('environments.set') }}
          <span v-if="secret.fileName">{{ secret.fileName }}</span>
        </p>
        <div class="mt-1 flex gap-2">
          <Button
            v-if="secret.allowedActions?.includes('reveal')"
            variant="ghost"
            :data-testid="`${prefix}-reveal`"
            @click="reveal(secret)"
            >{{ t('environments.reveal') }}</Button
          >
          <Button
            v-if="secret.allowedActions?.includes('grant')"
            variant="ghost"
            :data-testid="`${prefix}-grant`"
            @click="openGrant(secret)"
            >{{ t('environments.grant') }}</Button
          >
        </div>
      </li>
    </ul>

    <Sheet :open="credOpen" :title="t('environments.createCredential')" @close="closeCredential">
      <form
        id="cred-form"
        class="grid gap-3"
        data-testid="cred-form"
        @submit.prevent="createCredential"
      >
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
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
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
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

    <Dialog :open="revealOpen" :title="t('environments.revealed')" @close="closeReveal">
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <p class="text-sm">{{ revealedName }}</p>
      <pre
        v-if="revealedSecret"
        class="mt-3 whitespace-pre-wrap font-mono text-sm"
        :data-testid="secretTestId || 'env-secret'"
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
