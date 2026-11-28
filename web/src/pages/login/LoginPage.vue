<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query'
import { ref } from 'vue'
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
  <div class="mx-auto flex min-h-[70vh] max-w-md items-center px-6">
    <form
      class="w-full space-y-5 rounded-2xl border border-neutral-200 bg-white p-8 shadow-sm"
      @submit.prevent="submit"
    >
      <div>
        <p class="text-sm tracking-wide text-neutral-500">{{ t('app.name') }}</p>
        <h1 class="mt-1 text-2xl font-semibold">{{ t('login.title') }}</h1>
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
    </form>
  </div>
</template>
