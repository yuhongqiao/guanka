<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import { queryClient } from '@/api/query'
import Alert from '@/components/ui/alert.vue'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import { errorText, fieldMessage } from '@/lib/errors'

const { t } = useI18n()
const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const canCreate = computed(
  () =>
    me.data.value?.isAdmin === true ||
    me.data.value?.globalRole === 'admin' ||
    me.data.value?.globalRole === 'manager',
)
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = ref('')
const name = ref('')
const error = ref<unknown>(null)
const saving = ref(false)

const {
  data: projects,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})

async function create() {
  error.value = null
  saving.value = true
  try {
    await call(api.POST('/api/projects', { body: { code: code.value, name: name.value } }))
    code.value = ''
    name.value = ''
    await queryClient.invalidateQueries({ queryKey: ['projects'] })
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="mx-auto max-w-3xl space-y-6 p-6">
    <h1 class="text-2xl font-semibold">{{ t('projects.title') }}</h1>
    <form
      v-if="canCreate"
      class="grid gap-3 rounded-lg border bg-white p-4 sm:grid-cols-3"
      @submit.prevent="create"
    >
      <div>
        <Label for="project-code">{{ t('projects.code') }}</Label>
        <Input id="project-code" v-model="code" class="mt-1" required />
        <p class="text-sm text-red-600">{{ fieldMessage(translate, error, 'body.code') }}</p>
      </div>
      <div>
        <Label for="project-name">{{ t('projects.name') }}</Label>
        <Input id="project-name" v-model="name" class="mt-1" required />
        <p class="text-sm text-red-600">{{ fieldMessage(translate, error, 'body.name') }}</p>
      </div>
      <div class="flex items-end">
        <Button type="submit" :disabled="saving">{{ t('projects.create') }}</Button>
      </div>
      <Alert v-if="error" class="sm:col-span-3">{{ errorText(translate, error) }}</Alert>
    </form>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <div v-if="(projects?.items.length ?? 0) === 0" class="space-y-2 text-sm text-neutral-600">
        <p>{{ t('projects.empty') }}</p>
        <p>{{ canCreate ? t('projects.emptyAdmin') : t('projects.emptyUser') }}</p>
      </div>
      <ul v-else class="space-y-2">
        <li v-for="item in projects?.items ?? []" :key="item.id">
          <RouterLink
            class="flex items-center justify-between rounded-2xl border border-neutral-200 bg-white px-5 py-4 shadow-sm hover:border-orange-800"
            :to="`/projects/${item.code}`"
          >
            <span>
              <span class="block font-medium text-neutral-900">{{ item.name }}</span>
              <span class="text-sm text-neutral-500">{{ item.code }}</span>
            </span>
            <span aria-hidden="true" class="text-neutral-400">→</span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
  </section>
</template>
