<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { errorText, fieldMessage } from '@/lib/errors'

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
    await router.push('/projects')
  } catch (err) {
    error.value = err
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <div class="grid min-h-screen lg:grid-cols-[minmax(0,1fr)_28rem]">
    <section class="hidden flex-col justify-between bg-neutral-950 px-12 py-12 text-white lg:flex">
      <p class="flex items-center gap-3 text-lg font-semibold">
        <span class="grid size-8 place-items-center rounded-md bg-orange-700 text-sm">关</span>
        {{ t('app.name') }}
      </p>
      <div>
        <p class="max-w-md text-4xl leading-tight font-semibold tracking-tight">
          {{ t('register.lead') }}
        </p>
        <p class="mt-4 text-neutral-400">{{ t('register.aside') }}</p>
      </div>
      <p class="text-sm text-neutral-500">{{ t('register.title') }}</p>
    </section>
    <div v-if="!allowSignup" class="flex w-full flex-col justify-center gap-5 px-8 py-16 sm:px-14">
      <h1 class="text-2xl font-semibold tracking-tight">{{ t('register.title') }}</h1>
      <p class="text-sm text-neutral-600">
        {{ optionsPending && !optionsError ? t('states.loading') : t('register.closed') }}
      </p>
      <p class="text-sm text-neutral-500">
        <RouterLink class="text-orange-800 underline" to="/login">{{
          t('register.signIn')
        }}</RouterLink>
      </p>
    </div>
    <form
      v-else
      class="flex w-full flex-col justify-center gap-5 px-8 py-16 sm:px-14"
      @submit.prevent="submit"
    >
      <div class="lg:hidden">
        <p class="text-sm text-neutral-500">{{ t('app.name') }}</p>
      </div>
      <div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('register.title') }}</h1>
      </div>
      <Alert v-if="showAlert(error)">{{ errorText(translate, error) }}</Alert>
      <p v-if="mismatch" class="text-sm text-red-600">{{ t('register.mismatch') }}</p>
      <div>
        <Label for="name">{{ t('register.name') }}</Label>
        <Input id="name" v-model="name" name="name" autocomplete="name" class="mt-1" required />
        <p class="mt-1 text-sm text-red-600">{{ fieldMessage(translate, error, 'body.name') }}</p>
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
        />
        <p class="mt-1 text-sm text-red-600">{{ fieldMessage(translate, error, 'body.email') }}</p>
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
        />
        <p class="mt-1 text-sm text-neutral-500">{{ t('register.passwordHint') }}</p>
        <p class="mt-1 text-sm text-red-600">
          {{ fieldMessage(translate, error, 'body.password') }}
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
      <Button class="w-full" type="submit" :disabled="pending">{{ t('register.submit') }}</Button>
      <p class="text-sm text-neutral-500">
        {{ t('register.hasAccount') }}
        <RouterLink class="text-orange-800 underline" to="/login">{{
          t('register.signIn')
        }}</RouterLink>
      </p>
    </form>
  </div>
</template>
