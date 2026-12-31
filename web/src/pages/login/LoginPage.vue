<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { succeeded } from '@/lib/toast'
import BrandMark from '@/components/BrandMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { productName } from '@/lib/brand'
import { errorText, fieldMessage } from '@/lib/errors'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const client = useQueryClient()
const { data: options } = useQuery({
  queryKey: ['auth-options'],
  queryFn: () => call(api.GET('/api/auth/options')),
  retry: false,
})
const allowSignup = computed(() => options.value?.allowSignup === true)
const brand = computed(() => productName(options.value?.systemName, String(t('app.name'))))
const oidcEnabled = computed(() => options.value?.oidcEnabled === true)
const oidcLabel = computed(() => options.value?.oidcButtonText || t('login.sso'))
const oidcNotice = computed(() => {
  const code = route.query.oidc
  if (typeof code !== 'string' || code === '') return ''
  const key = `errors.${code}`
  const text = String(t(key))
  return text === key ? String(t('errors.UNKNOWN', { code })) : text
})
const email = ref('')
const password = ref('')
const error = ref<unknown>(null)
const pending = ref(false)
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

async function submit() {
  error.value = null
  pending.value = true
  try {
    const user = await call(
      api.POST('/api/auth/login', {
        body: {
          ...(email.value.includes('@') ? { email: email.value } : { username: email.value }),
          password: password.value,
        },
      }),
    )
    client.setQueryData(['me'], user)
    succeeded(translate('done.loggedIn'))
    if (user.mustChangePassword) {
      await router.push({ name: 'profile', hash: '#password' })
      return
    }
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/my'
    await router.push(redirect)
  } catch (err) {
    error.value = err
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <div class="flex min-h-screen items-center justify-center px-4 py-16">
    <form
      class="flex w-full max-w-md flex-col gap-5 rounded-lg border border-line bg-white p-8"
      @submit.prevent="submit"
    >
      <p class="flex items-center gap-2 text-base font-semibold text-ink">
        <BrandMark />
        {{ brand }}
      </p>
      <h1 class="text-xl font-semibold text-ink">{{ t('login.title') }}</h1>
      <p class="text-sm text-muted">{{ t('login.lead') }}</p>
      <Alert v-if="oidcNotice">{{ oidcNotice }}</Alert>
      <Alert v-if="error && !fieldMessage(translate, error, 'body.email')">{{
        errorText(translate, error)
      }}</Alert>
      <div>
        <Label for="email">{{ t('login.email') }}</Label>
        <Input
          id="email"
          v-model="email"
          type="text"
          autocapitalize="none"
          spellcheck="false"
          autocomplete="username"
          class="mt-1"
          required
          :aria-invalid="fieldMessage(translate, error, 'body.email') ? 'true' : undefined"
        />
        <p class="mt-1 text-sm text-danger">{{ fieldMessage(translate, error, 'body.email') }}</p>
      </div>
      <div>
        <Label for="password">{{ t('login.password') }}</Label>
        <Input
          id="password"
          v-model="password"
          type="password"
          autocomplete="current-password"
          class="mt-1"
          required
          :aria-invalid="fieldMessage(translate, error, 'body.password') ? 'true' : undefined"
        />
        <p class="mt-1 text-sm text-danger">
          {{ fieldMessage(translate, error, 'body.password') }}
        </p>
      </div>
      <Button class="w-full" type="submit" :pending="pending">{{ t('login.submit') }}</Button>
      <a v-if="oidcEnabled" class="btn text-center" href="/api/auth/oidc/start">{{ oidcLabel }}</a>
      <p v-if="allowSignup" class="text-sm text-muted">
        {{ t('login.noAccount') }}
        <RouterLink to="/register">{{ t('login.register') }}</RouterLink>
      </p>
    </form>
  </div>
</template>
