<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import BrandMark from '@/components/BrandMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { productName } from '@/lib/brand'
import { errorText, fieldMessage, fieldReason } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const { t } = useI18n()
const router = useRouter()
const client = useQueryClient()
const {
  data: options,
  isPending: optionsPending,
  isError: optionsError,
} = useQuery({
  queryKey: ['auth-options'],
  queryFn: () => call(api.GET('/api/auth/options')),
  retry: false,
})
const allowSignup = computed(() => options.value?.allowSignup === true)
const brand = computed(() => productName(options.value?.systemName, String(t('app.name'))))
const name = ref('')
const email = ref('')
const password = ref('')
const confirm = ref('')
const mismatch = ref(false)
const error = ref<unknown>(null)
const pending = ref(false)
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))

function showAlert(err: unknown) {
  if (err instanceof ApiError && err.code === 'ALREADY_EXISTS') return true
  return Boolean(err) && !fieldMessage(translate, err, 'body.email')
}

async function submit() {
  error.value = null
  mismatch.value = password.value !== confirm.value
  if (mismatch.value) return
  pending.value = true
  try {
    const user = await call(
      api.POST('/api/auth/register', {
        body: { name: name.value, email: email.value, password: password.value },
      }),
    )
    client.setQueryData(['me'], user)
    succeeded(translate('done.signedUp'))
    await router.push('/projects')
  } catch (err) {
    error.value = err
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <div class="flex min-h-screen items-center justify-center px-4 py-16">
    <div
      v-if="!allowSignup"
      class="flex w-full max-w-md flex-col gap-5 rounded-lg border border-line bg-white p-8"
    >
      <h1 class="text-xl font-semibold text-ink">{{ t('register.title') }}</h1>
      <p class="text-sm text-muted">
        {{ optionsPending && !optionsError ? t('states.loading') : t('register.closed') }}
      </p>
      <p class="text-sm text-muted">
        <RouterLink to="/login">{{ t('register.signIn') }}</RouterLink>
      </p>
    </div>
    <form
      v-else
      class="flex w-full max-w-md flex-col gap-5 rounded-lg border border-line bg-white p-8"
      @submit.prevent="submit"
    >
      <p class="flex items-center gap-2 text-base font-semibold text-ink">
        <BrandMark />
        {{ brand }}
      </p>
      <h1 class="text-xl font-semibold text-ink">{{ t('register.title') }}</h1>
      <p class="text-sm text-muted">{{ t('register.lead') }}</p>
      <Alert v-if="showAlert(error)">{{ errorText(translate, error) }}</Alert>
      <p v-if="mismatch" class="text-sm text-danger">{{ t('register.mismatch') }}</p>
      <div>
        <Label for="name">{{ t('register.name') }}</Label>
        <Input
          id="name"
          v-model="name"
          name="name"
          autocomplete="name"
          class="mt-1"
          required
          :aria-invalid="fieldMessage(translate, error, 'body.name') ? 'true' : undefined"
        />
        <p class="mt-1 text-sm text-danger">{{ fieldMessage(translate, error, 'body.name') }}</p>
      </div>
      <div>
        <Label for="email">{{ t('register.email') }}</Label>
        <Input
          id="email"
          v-model="email"
          name="email"
          type="email"
          autocomplete="username"
          class="mt-1"
          required
          :aria-invalid="fieldMessage(translate, error, 'body.email') ? 'true' : undefined"
        />
        <p class="mt-1 text-sm text-danger">{{ fieldMessage(translate, error, 'body.email') }}</p>
      </div>
      <div>
        <Label for="password">{{ t('register.password') }}</Label>
        <Input
          id="password"
          v-model="password"
          name="password"
          type="password"
          autocomplete="new-password"
          class="mt-1"
          required
          :aria-invalid="fieldReason(translate, error, 'body.password') ? 'true' : undefined"
        />
        <p class="mt-1 text-sm text-muted">{{ t('register.passwordHint') }}</p>
        <p class="mt-1 text-sm text-danger">
          {{ fieldReason(translate, error, 'body.password') }}
        </p>
      </div>
      <div>
        <Label for="confirm">{{ t('register.confirm') }}</Label>
        <Input
          id="confirm"
          v-model="confirm"
          name="confirm"
          type="password"
          autocomplete="new-password"
          class="mt-1"
          required
        />
      </div>
      <Button class="w-full" type="submit" :pending="pending">{{ t('register.submit') }}</Button>
      <p class="text-sm text-muted">
        {{ t('register.hasAccount') }}
        <RouterLink to="/login">{{ t('register.signIn') }}</RouterLink>
      </p>
    </form>
  </div>
</template>
