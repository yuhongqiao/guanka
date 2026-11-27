<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import { LIST_LIMIT, queryClient } from '@/api/query'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { errorText } from '@/lib/errors'

const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const email = ref('')
const name = ref('')
const password = ref('')
const isAdmin = ref(false)
const error = ref<unknown>(null)
const resetFor = ref('')
const nextPassword = ref('')

const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const {
  data: users,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: ['users'],
  enabled: computed(() => me.value?.isAdmin === true),
  queryFn: () => call(api.GET('/api/users', { params: { query: { limit: String(LIST_LIMIT) } } })),
})

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['users'] })
}

async function create() {
  error.value = null
  try {
    await call(
      api.POST('/api/users', {
        body: {
          email: email.value,
          name: name.value,
          password: password.value,
          isAdmin: isAdmin.value,
        },
      }),
    )
    email.value = ''
    name.value = ''
    password.value = ''
    isAdmin.value = false
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function toggleStatus(user: { id: string; status: string }) {
  const next = user.status === 'disabled' ? 'active' : 'disabled'
  if (next === 'disabled' && !window.confirm(translate('users.confirmDisable'))) return
  void setStatus(user.id, next)
}

async function setStatus(id: string, status: string) {
  error.value = null
  try {
    await call(
      api.PATCH('/api/users/{userId}', { params: { path: { userId: id } }, body: { status } }),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function reset(id: string) {
  error.value = null
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: id } },
        body: { password: nextPassword.value },
      }),
    )
    resetFor.value = ''
    nextPassword.value = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <section class="mx-auto max-w-4xl space-y-6 p-6">
    <h1 class="text-2xl font-semibold">{{ t('users.title') }}</h1>
    <p v-if="me && !me.isAdmin">{{ t('states.forbidden') }}</p>
    <template v-else-if="me?.isAdmin">
      <form
        class="grid gap-3 rounded-lg border bg-white p-4 md:grid-cols-2"
        @submit.prevent="create"
      >
        <div>
          <Label for="user-email">{{ t('users.email') }}</Label>
          <Input id="user-email" v-model="email" type="email" class="mt-1" required />
        </div>
        <div>
          <Label for="user-name">{{ t('users.name') }}</Label>
          <Input id="user-name" v-model="name" class="mt-1" required />
        </div>
        <div>
          <Label for="user-password">{{ t('users.password') }}</Label>
          <Input id="user-password" v-model="password" type="password" class="mt-1" required />
        </div>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="isAdmin" type="checkbox" />
          {{ t('users.admin') }}
        </label>
        <Button type="submit">{{ t('actions.create') }}</Button>
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      </form>
      <AsyncState
        :pending="isPending"
        :error="loadError"
        :empty="!users?.items.length"
        @retry="refetch()"
      >
        <p v-if="(users?.total ?? 0) > LIST_LIMIT" class="mb-2 text-sm text-neutral-500">
          {{ t('states.onlyFirst', { limit: LIST_LIMIT }) }}
        </p>
        <ul class="divide-y rounded-lg border bg-white">
          <li v-for="user in users?.items ?? []" :key="user.id" class="space-y-2 px-4 py-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p class="font-medium">{{ user.name }}</p>
                <p class="text-sm text-neutral-500">{{ user.email }}</p>
              </div>
              <div class="flex gap-2">
                <Button variant="ghost" @click="toggleStatus(user)">
                  {{ user.status === 'disabled' ? t('users.enable') : t('users.disable') }}
                </Button>
                <Button variant="ghost" @click="resetFor = user.id">{{ t('users.reset') }}</Button>
              </div>
            </div>
            <form v-if="resetFor === user.id" class="flex gap-2" @submit.prevent="reset(user.id)">
              <Label class="sr-only" :for="`reset-${user.id}`">{{ t('users.newPassword') }}</Label>
              <Input :id="`reset-${user.id}`" v-model="nextPassword" type="password" required />
              <Button type="submit">{{ t('actions.save') }}</Button>
            </form>
          </li>
        </ul>
      </AsyncState>
    </template>
  </section>
</template>
