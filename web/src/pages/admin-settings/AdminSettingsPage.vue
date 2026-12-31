<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import SettingsPage from '@/components/templates/SettingsPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText, fieldMessage } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { PHASES } from '@/lib/phases'

const sections = ['general', 'access', 'gates', 'mail', 'oidc', 'signup'] as const
type Section = (typeof sections)[number]

const route = useRoute()
const router = useRouter()
const client = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function isSection(value: unknown): value is Section {
  return typeof value === 'string' && (sections as readonly string[]).includes(value)
}

const section = computed<Section>(() =>
  isSection(route.query.section) ? route.query.section : 'general',
)

const systemName = ref('')
const companyName = ref('')
const allowEveryone = ref(false)
const criteria = reactive<Record<string, string>>({})
for (const phase of PHASES) criteria[phase] = ''
const host = ref('')
const port = ref('')
const encryption = ref('none')
const username = ref('')
const password = ref('')
const from = ref('')
const recipient = ref('')
const oidcEnabled = ref(false)
const issuer = ref('')
const clientId = ref('')
const clientSecret = ref('')
const buttonText = ref('')
const oidcDomains = ref('')
const autoCreate = ref(false)
const allowSignup = ref(false)
const signupDomains = ref('')
const formError = ref<unknown>(null)
const pending = ref('')

const loaded = useQuery({
  queryKey: ['admin-settings'],
  retry: false,
  refetchOnWindowFocus: false,
  queryFn: async () => {
    const [general, access, gates, mail, oidc, signup] = await Promise.all([
      call(api.GET('/api/admin/settings/general')),
      call(api.GET('/api/admin/settings/access')),
      call(api.GET('/api/admin/settings/gates')),
      call(api.GET('/api/admin/settings/mail')),
      call(api.GET('/api/admin/settings/oidc')),
      call(api.GET('/api/admin/settings/signup')),
    ])
    return { general, access, gates, mail, oidc, signup }
  },
})

const data = computed(() => loaded.data.value)

watch(
  data,
  (value) => {
    if (!value) return
    systemName.value = value.general.systemName
    companyName.value = value.general.companyName
    allowEveryone.value = value.access.allowEveryone
    for (const phase of PHASES) {
      const row = value.gates.phases.find((item) => item.phase === phase)
      criteria[phase] = (row?.criteria ?? []).join('\n')
    }
    host.value = value.mail.host
    port.value = value.mail.port ? String(value.mail.port) : ''
    encryption.value = value.mail.encryption || 'none'
    username.value = value.mail.username
    from.value = value.mail.from
    oidcEnabled.value = value.oidc.enabled
    issuer.value = value.oidc.issuer
    clientId.value = value.oidc.clientId
    buttonText.value = value.oidc.buttonText
    oidcDomains.value = value.oidc.emailDomains.join('\n')
    autoCreate.value = value.oidc.autoCreate
    allowSignup.value = value.signup.allowSignup
    signupDomains.value = value.signup.emailDomains.join('\n')
  },
  { immediate: true },
)

function setSection(next: Section) {
  formError.value = null
  void router.replace({ query: { section: next } })
}

function lines(value: string): string[] {
  return value
    .split('\n')
    .map((item) => item.trim())
    .filter((item) => item !== '')
}

function field(location: string) {
  return fieldMessage(translate, formError.value, location)
}

async function run(name: string, action: () => Promise<void>) {
  formError.value = null
  pending.value = name
  try {
    await action()
    succeeded(translate('actions.saved'))
  } catch (err) {
    formError.value = err
  } finally {
    pending.value = ''
  }
}

function saveGeneral() {
  return run('general', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/general', {
        body: { systemName: systemName.value, companyName: companyName.value },
      }),
    )
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, general: saved })
  })
}

function saveAccess() {
  return run('access', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/access', { body: { allowEveryone: allowEveryone.value } }),
    )
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, access: saved })
  })
}

function saveGates() {
  return run('gates', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/gates', {
        body: {
          phases: PHASES.map((phase) => ({ phase, criteria: lines(criteria[phase] ?? '') })),
        },
      }),
    )
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, gates: saved })
  })
}

function saveMail() {
  return run('mail', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/mail', {
        body: {
          host: host.value,
          port: Number(port.value),
          encryption: encryption.value,
          username: username.value,
          from: from.value,
          ...(password.value ? { password: password.value } : {}),
        },
      }),
    )
    password.value = ''
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, mail: saved })
  })
}

async function sendTest() {
  formError.value = null
  pending.value = 'test'
  try {
    await call(api.POST('/api/admin/settings/mail/test', { body: { to: recipient.value } }))
    succeeded(translate('admin-settings.sent'))
  } catch (err) {
    formError.value = err
  } finally {
    pending.value = ''
  }
}

function saveOIDC() {
  return run('oidc', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/oidc', {
        body: {
          enabled: oidcEnabled.value,
          issuer: issuer.value,
          clientId: clientId.value,
          buttonText: buttonText.value,
          emailDomains: lines(oidcDomains.value),
          autoCreate: autoCreate.value,
          ...(clientSecret.value ? { clientSecret: clientSecret.value } : {}),
        },
      }),
    )
    clientSecret.value = ''
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, oidc: saved })
  })
}

function saveSignup() {
  return run('signup', async () => {
    const saved = await call(
      api.PUT('/api/admin/settings/signup', {
        body: { allowSignup: allowSignup.value, emailDomains: lines(signupDomains.value) },
      }),
    )
    const current = loaded.data.value
    if (current) client.setQueryData(['admin-settings'], { ...current, signup: saved })
    await client.invalidateQueries({ queryKey: ['auth-options'] })
  })
}
</script>

<template>
  <h1 class="mb-4 text-xl font-semibold">{{ t('admin-settings.title') }}</h1>
  <SettingsPage>
    <template #nav>
      <button
        v-for="item in sections"
        :key="item"
        type="button"
        class="rounded-md px-3 py-1.5 text-left text-sm"
        :class="section === item ? 'bg-primary-soft font-medium text-primary' : 'text-muted'"
        @click="setSection(item)"
      >
        {{ t(`admin-settings.${item}`) }}
      </button>
    </template>
    <AsyncState
      :pending="loaded.isPending.value"
      :error="loaded.error.value"
      @retry="loaded.refetch()"
    >
      <Alert v-if="formError" role="alert">{{ errorText(translate, formError) }}</Alert>
      <form
        v-if="data && section === 'general'"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
        @submit.prevent="saveGeneral"
      >
        <p v-if="!data.general.saved" class="text-sm text-muted">
          {{ t('admin-settings.unsaved') }}
        </p>
        <Label for="system-name">{{ t('admin-settings.systemName') }}</Label>
        <Input
          id="system-name"
          v-model="systemName"
          name="systemName"
          :aria-invalid="field('body.systemName') ? 'true' : undefined"
        />
        <p class="text-sm text-danger">{{ field('body.systemName') }}</p>
        <Label for="company-name">{{ t('admin-settings.companyName') }}</Label>
        <Input
          id="company-name"
          v-model="companyName"
          name="companyName"
          :aria-invalid="field('body.companyName') ? 'true' : undefined"
        />
        <p class="text-sm text-danger">{{ field('body.companyName') }}</p>
        <div class="flex justify-end">
          <Button type="submit" :pending="pending === 'general'">{{ t('actions.save') }}</Button>
        </div>
      </form>
      <form
        v-else-if="data && section === 'access'"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
        @submit.prevent="saveAccess"
      >
        <p v-if="!data.access.saved" class="text-sm text-muted">
          {{ t('admin-settings.unsaved') }}
        </p>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="allowEveryone" name="allowEveryone" type="checkbox" />
          {{ t('admin-settings.allowEveryone') }}
        </label>
        <div class="flex justify-end">
          <Button type="submit" :pending="pending === 'access'">{{ t('actions.save') }}</Button>
        </div>
      </form>
      <form
        v-else-if="data && section === 'gates'"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
        @submit.prevent="saveGates"
      >
        <p v-if="!data.gates.saved" class="text-sm text-muted">
          {{ t('admin-settings.gatesUnsaved') }}
        </p>
        <p class="text-sm text-muted">{{ t('admin-settings.criteriaHint') }}</p>
        <div v-for="phase in PHASES" :key="phase" class="space-y-1">
          <Label :for="`criteria-${phase}`">{{ t(`phase.${phase}`) }}</Label>
          <Textarea
            :id="`criteria-${phase}`"
            v-model="criteria[phase]"
            :name="`criteria-${phase}`"
            :aria-invalid="field('body.phases') ? 'true' : undefined"
          />
        </div>
        <p class="text-sm text-danger">{{ field('body.phases') }}</p>
        <div class="flex justify-end">
          <Button type="submit" :pending="pending === 'gates'">{{ t('actions.save') }}</Button>
        </div>
      </form>
      <div v-else-if="data && section === 'mail'" class="space-y-4">
        <form
          class="space-y-3 rounded-lg border border-line bg-white p-4"
          @submit.prevent="saveMail"
        >
          <p v-if="!data.mail.saved" class="text-sm text-muted">
            {{ t('admin-settings.mailUnsaved') }}
          </p>
          <Label for="mail-host">{{ t('admin-settings.host') }}</Label>
          <Input
            id="mail-host"
            v-model="host"
            name="host"
            :aria-invalid="field('body.host') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ field('body.host') }}</p>
          <Label for="mail-port">{{ t('admin-settings.port') }}</Label>
          <Input
            id="mail-port"
            v-model="port"
            name="port"
            inputmode="numeric"
            :aria-invalid="field('body.port') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ field('body.port') }}</p>
          <Label for="mail-encryption">{{ t('admin-settings.encryption') }}</Label>
          <Select id="mail-encryption" v-model="encryption" name="encryption">
            <option value="none">{{ t('admin-settings.none') }}</option>
            <option value="starttls">{{ t('admin-settings.starttls') }}</option>
            <option value="tls">{{ t('admin-settings.tls') }}</option>
          </Select>
          <Label for="mail-username">{{ t('admin-settings.username') }}</Label>
          <Input id="mail-username" v-model="username" name="username" />
          <Label for="mail-password">{{ t('admin-settings.password') }}</Label>
          <Input
            id="mail-password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="new-password"
          />
          <p v-if="data.mail.passwordSet" class="text-sm text-muted">
            {{ t('admin-settings.passwordSet') }}
          </p>
          <Label for="mail-from">{{ t('admin-settings.from') }}</Label>
          <Input
            id="mail-from"
            v-model="from"
            name="from"
            type="email"
            :aria-invalid="field('body.from') ? 'true' : undefined"
          />
          <p class="text-sm text-danger">{{ field('body.from') }}</p>
          <div class="flex justify-end">
            <Button type="submit" :pending="pending === 'mail'">{{ t('actions.save') }}</Button>
          </div>
        </form>
        <form
          class="space-y-3 rounded-lg border border-line bg-white p-4"
          @submit.prevent="sendTest"
        >
          <h2 class="text-base font-medium">{{ t('admin-settings.test') }}</h2>
          <Label for="mail-to">{{ t('admin-settings.to') }}</Label>
          <Input id="mail-to" v-model="recipient" name="to" type="email" required />
          <div class="flex justify-end">
            <Button type="submit" :pending="pending === 'test'">{{
              t('admin-settings.test')
            }}</Button>
          </div>
        </form>
      </div>
      <form
        v-else-if="data && section === 'oidc'"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
        @submit.prevent="saveOIDC"
      >
        <p v-if="!data.oidc.saved" class="text-sm text-muted">{{ t('admin-settings.unsaved') }}</p>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="oidcEnabled" name="oidcEnabled" type="checkbox" />
          {{ t('admin-settings.enabled') }}
        </label>
        <Label for="oidc-issuer">{{ t('admin-settings.issuer') }}</Label>
        <Input
          id="oidc-issuer"
          v-model="issuer"
          name="issuer"
          :aria-invalid="field('body.issuer') ? 'true' : undefined"
        />
        <p class="text-sm text-danger">{{ field('body.issuer') }}</p>
        <Label for="oidc-client">{{ t('admin-settings.clientId') }}</Label>
        <Input id="oidc-client" v-model="clientId" name="clientId" />
        <Label for="oidc-secret">{{ t('admin-settings.clientSecret') }}</Label>
        <Input
          id="oidc-secret"
          v-model="clientSecret"
          name="clientSecret"
          type="password"
          autocomplete="new-password"
        />
        <p v-if="data.oidc.secretUnreadable" class="text-sm text-danger">
          {{ t('admin-settings.secretUnreadable') }}
        </p>
        <p v-else-if="data.oidc.clientSecretSet" class="text-sm text-muted">
          {{ t('admin-settings.secretSet') }}
        </p>
        <Label for="oidc-button">{{ t('admin-settings.buttonText') }}</Label>
        <Input id="oidc-button" v-model="buttonText" name="buttonText" />
        <Label for="oidc-domains">{{ t('admin-settings.domains') }}</Label>
        <Textarea id="oidc-domains" v-model="oidcDomains" name="oidcDomains" />
        <p class="text-sm text-muted">{{ t('admin-settings.oidcDomainsHint') }}</p>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="autoCreate" name="autoCreate" type="checkbox" />
          {{ t('admin-settings.autoCreate') }}
        </label>
        <Label for="oidc-callback">{{ t('admin-settings.callback') }}</Label>
        <Input id="oidc-callback" :model-value="data.oidc.callbackUrl" name="callback" readonly />
        <div class="flex justify-end">
          <Button type="submit" :pending="pending === 'oidc'">{{ t('actions.save') }}</Button>
        </div>
      </form>
      <form
        v-else-if="data && section === 'signup'"
        class="space-y-3 rounded-lg border border-line bg-white p-4"
        @submit.prevent="saveSignup"
      >
        <p v-if="!data.signup.saved" class="text-sm text-muted">
          {{ t('admin-settings.unsaved') }}
        </p>
        <label class="flex items-center gap-2 text-sm">
          <input
            v-model="allowSignup"
            name="allowSignup"
            type="checkbox"
            :disabled="data.signup.forcedByEnv"
          />
          {{ t('admin-settings.allowSignup') }}
        </label>
        <p v-if="data.signup.forcedByEnv" class="text-sm text-muted">
          {{ t('admin-settings.forced') }}
        </p>
        <Label for="signup-domains">{{ t('admin-settings.domains') }}</Label>
        <Textarea id="signup-domains" v-model="signupDomains" name="signupDomains" />
        <p class="text-sm text-muted">{{ t('admin-settings.signupDomainsHint') }}</p>
        <div class="flex justify-end">
          <Button type="submit" :pending="pending === 'signup'">{{ t('actions.save') }}</Button>
        </div>
      </form>
    </AsyncState>
  </SettingsPage>
</template>
