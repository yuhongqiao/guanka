<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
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
      api.POST('/api/auth/login', { body: { email: email.value, password: password.value } }),
    )
    client.setQueryData(['me'], user)
    if (user.mustChangePassword) {
      await router.push({ name: 'profile', hash: '#password' })
      return
    }
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/projects'
    await router.push(redirect)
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
          {{ t('login.lead') }}
        </p>
        <p class="mt-4 text-neutral-400">{{ t('login.aside') }}</p>
      </div>
      <p class="text-sm text-neutral-500">{{ t('login.title') }}</p>
    </section>
    <form
      class="flex w-full flex-col justify-center gap-5 px-8 py-16 sm:px-14"
      @submit.prevent="submit"
    >
      <div class="lg:hidden">
        <p class="text-sm text-neutral-500">{{ t('app.name') }}</p>
      </div>
      <div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('login.title') }}</h1>
      </div>
      <Alert v-if="error && !fieldMessage(translate, error, 'body.email')">{{
        errorText(translate, error)
      }}</Alert>
      <div>
        <Label for="email">{{ t('login.email') }}</Label>
        <Input
          id="email"
          v-model="email"
          type="email"
          autocomplete="username"
          class="mt-1"
          required
        />
        <p class="mt-1 text-sm text-red-600">{{ fieldMessage(translate, error, 'body.email') }}</p>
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
        />
        <p class="mt-1 text-sm text-red-600">
          {{ fieldMessage(translate, error, 'body.password') }}
        </p>
      </div>
      <Button class="w-full" type="submit" :disabled="pending">{{ t('login.submit') }}</Button>
      <p v-if="allowSignup" class="text-sm text-neutral-500">
        {{ t('login.noAccount') }}
        <RouterLink class="text-orange-800 underline" to="/register">{{
          t('login.register')
        }}</RouterLink>
      </p>
    </form>
  </div>
</template>
