<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'

const route = useRoute()
const client = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const userId = computed(() => String(route.params.userId))
const projectCode = ref('')
const role = ref('developer')
const password = ref('')
const formError = ref('')
const resetNotice = ref('')
const resetPassword = ref('')

const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const person = useQuery({
  queryKey: computed(() => ['user', userId.value]),
  queryFn: () =>
    call(api.GET('/api/users/{userId}', { params: { path: { userId: userId.value } } })),
})
const memberships = useQuery({
  queryKey: computed(() => ['user-projects', userId.value]),
  queryFn: () =>
    call(api.GET('/api/users/{userId}/projects', { params: { path: { userId: userId.value } } })),
})
const projects = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})

const canManage = computed(
  () => me.data.value?.isAdmin === true || me.data.value?.globalRole === 'admin',
)
const joined = computed(
  () => new Set((memberships.data.value?.items ?? []).map((item) => item.code)),
)
const available = computed(() =>
  (projects.data.value?.items ?? []).filter((item) => !joined.value.has(item.code)),
)

async function refresh() {
  await client.invalidateQueries({ queryKey: ['user-projects', userId.value] })
}

async function addProject() {
  formError.value = ''
  const account = person.data.value
  if (!account || !projectCode.value) return
  try {
    await call(
      api.POST('/api/projects/{project}/members', {
        params: { path: { project: projectCode.value } },
        body: { email: account.email, role: role.value },
      }),
    )
    projectCode.value = ''
    await refresh()
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function reset() {
  formError.value = ''
  resetNotice.value = ''
  const next = password.value
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: userId.value } },
        body: { password: next },
      }),
    )
    password.value = ''
    resetPassword.value = next
    resetNotice.value = translate('org-users.resetHint')
    await client.invalidateQueries({ queryKey: ['user', userId.value] })
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}
</script>

<template>
  <section class="mx-auto max-w-3xl space-y-6 p-6">
    <RouterLink class="text-sm underline" to="/org/users">{{ t('org-users.back') }}</RouterLink>
    <AsyncState
      :pending="person.isPending.value"
      :error="person.error.value"
      @retry="person.refetch()"
    >
      <header class="space-y-1">
        <h1 class="text-xl font-semibold">{{ person.data.value?.name }}</h1>
        <p class="text-sm text-neutral-600">{{ person.data.value?.email }}</p>
        <p class="text-sm text-neutral-600">
          {{ person.data.value?.departmentName }}
          <span v-if="person.data.value?.jobTitle"> · {{ person.data.value?.jobTitle }}</span>
          · {{ t(`org-users.${person.data.value?.globalRole || 'user'}`) }}
          ·
          {{
            person.data.value?.locked
              ? t('org-users.locked')
              : t(`org-users.${person.data.value?.status || 'active'}`)
          }}
        </p>
        <p v-if="person.data.value?.lastLoginAt" class="text-sm text-neutral-500">
          {{ t('org-users.lastLogin') }} {{ showWhen(person.data.value.lastLoginAt) }}
        </p>
        <p v-if="person.data.value?.mustChangePassword" class="text-sm">
          {{ t('org-users.mustChange') }}
        </p>
      </header>

      <h2 class="font-medium">{{ t('org-users.projects') }}</h2>
      <p v-if="(memberships.data.value?.items.length ?? 0) === 0">
        {{ t('org-users.noProjects') }}
      </p>
      <table v-else class="w-full text-sm">
        <thead>
          <tr class="border-b text-left">
            <th>{{ t('org-users.project') }}</th>
            <th>{{ t('org-users.projectRole') }}</th>
            <th>{{ t('org-users.status') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in memberships.data.value?.items ?? []" :key="item.code" class="border-b">
            <td>
              <RouterLink class="underline" :to="`/projects/${item.code}`"
                >{{ item.name }} · {{ item.code }}</RouterLink
              >
            </td>
            <td>{{ t(`role.${item.role}`) }}</td>
            <td>{{ t(`org-users.${item.status}`) }}</td>
          </tr>
        </tbody>
      </table>

      <form v-if="canManage" class="space-y-2" @submit.prevent="addProject">
        <h2 class="font-medium">{{ t('org-users.addProject') }}</h2>
        <p v-if="projects.isPending.value" class="text-sm text-neutral-500">
          {{ t('states.loading') }}
        </p>
        <p v-else-if="(projects.data.value?.items.length ?? 0) === 0">
          {{ t('org-users.noProjectYet') }}
          <RouterLink class="underline" to="/projects">{{ t('projects.title') }}</RouterLink>
        </p>
        <p v-else-if="available.length === 0">{{ t('org-users.onEvery') }}</p>
        <template v-else>
          <Label for="join-project">{{ t('org-users.project') }}</Label>
          <Select id="join-project" v-model="projectCode" name="project" required>
            <option value="">{{ t('org-users.any') }}</option>
            <option v-for="item in available" :key="item.id" :value="item.code">
              {{ item.name }} · {{ item.code }}
            </option>
          </Select>
          <Label for="join-role">{{ t('org-users.projectRole') }}</Label>
          <Select id="join-role" v-model="role" name="role">
            <option
              v-for="item in ['manager', 'developer', 'tester', 'business', 'guest']"
              :key="item"
              :value="item"
            >
              {{ t(`role.${item}`) }}
            </option>
          </Select>
          <Button type="submit">{{ t('org-users.addProject') }}</Button>
        </template>
      </form>

      <form v-if="canManage" class="space-y-2" @submit.prevent="reset">
        <h2 class="font-medium">{{ t('org-users.reset') }}</h2>
        <Label for="reset-password">{{ t('org-users.password') }}</Label>
        <Input
          id="reset-password"
          v-model="password"
          name="reset-password"
          type="password"
          required
        />
        <Button type="submit">{{ t('org-users.reset') }}</Button>
        <p v-if="resetNotice" role="status">
          {{ resetNotice }}
          <span class="font-mono">{{ resetPassword }}</span>
        </p>
      </form>
      <p v-if="formError" role="alert">{{ formError }}</p>
    </AsyncState>
  </section>
</template>
