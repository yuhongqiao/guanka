<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { errorText } from '@/lib/errors'
import { suggestPassword } from '@/lib/password'

const { t } = useI18n()
const client = useQueryClient()
const route = useRoute()
const router = useRouter()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const formError = ref('')
const adding = ref(false)
const handed = ref<{ id: string; name: string; email: string; password: string } | null>(null)
const batching = ref(false)
const batchText = ref('')
const copied = ref(false)
const batchPassword = ref('')
const batchLines = ref<{ line: number; ok: boolean; code?: string }[]>([])
const draft = ref({
  id: '',
  name: '',
  email: '',
  password: '',
  jobTitle: '',
  phone: '',
  globalRole: 'user',
  departmentId: '',
  status: 'active',
})

const page = computed(() => Math.max(1, Number(route.query.page ?? 1) || 1))
const q = computed(() => String(route.query.q ?? ''))
const role = computed(() => String(route.query.role ?? ''))
const status = computed(() => String(route.query.status ?? ''))
const departmentId = computed(() => String(route.query.departmentId ?? ''))

const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const departments = useQuery({
  queryKey: ['departments'],
  queryFn: () => call(api.GET('/api/departments')),
})
const users = useQuery({
  queryKey: computed(() => [
    'users',
    page.value,
    q.value,
    role.value,
    status.value,
    departmentId.value,
  ]),
  queryFn: () =>
    call(
      api.GET('/api/users', {
        params: {
          query: {
            limit: '20',
            offset: String((page.value - 1) * 20),
            q: q.value,
            role: role.value,
            status: status.value,
            departmentId: departmentId.value,
          },
        },
      }),
    ),
})

const pages = computed(() => Math.max(1, Math.ceil((users.data.value?.total ?? 0) / 20)))
const filtered = computed(
  () => q.value !== '' || role.value !== '' || status.value !== '' || departmentId.value !== '',
)
const canManage = computed(
  () => me.data.value?.isAdmin === true || me.data.value?.globalRole === 'admin',
)

function write(next: Record<string, string>) {
  void router.replace({ query: { ...route.query, ...next } })
}

async function refresh() {
  await client.invalidateQueries({ queryKey: ['users'] })
}

function blankDraft() {
  draft.value = {
    id: '',
    name: '',
    email: '',
    password: '',
    jobTitle: '',
    phone: '',
    globalRole: 'user',
    departmentId: '',
    status: 'active',
  }
}

function openAdd() {
  handed.value = null
  copied.value = false
  blankDraft()
  draft.value.password = suggestPassword()
  formError.value = ''
  adding.value = true
}

async function copyPassword(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    copied.value = true
  } catch {
    copied.value = false
  }
}

async function createUser() {
  formError.value = ''
  const password = draft.value.password
  try {
    const created = await call(
      api.POST('/api/users', {
        body: {
          email: draft.value.email,
          name: draft.value.name,
          password,
          globalRole: draft.value.globalRole,
          jobTitle: draft.value.jobTitle,
          phone: draft.value.phone,
          departmentId: draft.value.departmentId,
        },
      }),
    )
    handed.value = {
      id: created.id,
      name: created.name,
      email: created.email,
      password,
    }
    await refresh()
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function submitBatch() {
  formError.value = ''
  try {
    const report = await call(
      api.POST('/api/users/batch', {
        body: { password: batchPassword.value, text: batchText.value },
      }),
    )
    batchLines.value = report.items
    await refresh()
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function readFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  batchText.value = await file.text()
}
</script>

<template>
  <section class="space-y-4 p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">{{ t('org-users.title') }}</h1>
        <p class="mt-1 text-sm text-neutral-600">{{ t('org-users.lead') }}</p>
      </div>
      <div v-if="canManage" class="flex gap-2">
        <Button @click="openAdd">{{ t('org-users.add') }}</Button>
        <Button variant="ghost" @click="batching = true">{{ t('org-users.batch') }}</Button>
      </div>
    </div>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent>
      <label class="text-sm">
        {{ t('org-users.search') }}
        <Input
          class="mt-1"
          :model-value="q"
          name="q"
          :placeholder="t('org-users.search')"
          :aria-label="t('org-users.search')"
          @update:model-value="write({ q: String($event), page: '1' })"
        />
      </label>
      <label class="text-sm">
        {{ t('org-users.department') }}
        <select
          class="mt-1 block"
          :aria-label="t('org-users.department')"
          :value="departmentId"
          @change="write({ departmentId: ($event.target as HTMLSelectElement).value, page: '1' })"
        >
          <option value="">{{ t('org-users.anyDepartment') }}</option>
          <option
            v-for="item in departments.data.value?.items ?? []"
            :key="item.id"
            :value="item.id"
          >
            {{ item.name }}
          </option>
        </select>
      </label>
      <label class="text-sm">
        {{ t('org-users.role') }}
        <select
          class="mt-1 block"
          :aria-label="t('org-users.role')"
          :value="role"
          @change="write({ role: ($event.target as HTMLSelectElement).value, page: '1' })"
        >
          <option value="">{{ t('org-users.anyRole') }}</option>
          <option value="admin">{{ t('org-users.admin') }}</option>
          <option value="manager">{{ t('org-users.manager') }}</option>
          <option value="user">{{ t('org-users.user') }}</option>
        </select>
      </label>
      <label class="text-sm">
        {{ t('org-users.status') }}
        <select
          class="mt-1 block"
          :aria-label="t('org-users.status')"
          :value="status"
          @change="write({ status: ($event.target as HTMLSelectElement).value, page: '1' })"
        >
          <option value="">{{ t('org-users.anyStatus') }}</option>
          <option value="active">{{ t('org-users.active') }}</option>
          <option value="disabled">{{ t('org-users.disabled') }}</option>
          <option value="locked">{{ t('org-users.locked') }}</option>
        </select>
      </label>
      <Button
        v-if="filtered"
        type="button"
        variant="ghost"
        @click="write({ q: '', role: '', status: '', departmentId: '', page: '1' })"
      >
        {{ t('org-users.clear') }}
      </Button>
    </form>
    <p class="text-sm text-neutral-500">
      {{ t('org-users.count', { count: users.data.value?.total ?? 0 }) }}
    </p>
    <p v-if="formError" role="alert">{{ formError }}</p>
    <AsyncState
      :pending="users.isPending.value"
      :error="users.error.value"
      :empty="!filtered && (users.data.value?.items.length ?? 0) === 0"
      @retry="users.refetch()"
    >
      <div v-if="filtered && (users.data.value?.items.length ?? 0) === 0" class="space-y-2 text-sm">
        <p>{{ t('org-users.noMatch') }}</p>
      </div>
      <table v-else class="w-full text-sm">
        <thead>
          <tr class="border-b text-left">
            <th>{{ t('org-users.name') }}</th>
            <th>{{ t('org-users.email') }}</th>
            <th>{{ t('org-users.department') }}</th>
            <th>{{ t('org-users.job') }}</th>
            <th>{{ t('org-users.role') }}</th>
            <th>{{ t('org-users.status') }}</th>
            <th>{{ t('org-users.lastLogin') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in users.data.value?.items ?? []" :key="item.id" class="border-b">
            <td>
              <RouterLink class="font-medium underline" :to="`/org/users/${item.id}`">{{
                item.name
              }}</RouterLink>
            </td>
            <td>{{ item.email }}</td>
            <td>{{ item.departmentName }}</td>
            <td>{{ item.jobTitle }}</td>
            <td>{{ t(`org-users.${item.globalRole || 'user'}`) }}</td>
            <td>{{ item.locked ? t('org-users.locked') : t(`org-users.${item.status}`) }}</td>
            <td>{{ showWhen(item.lastLoginAt) }}</td>
          </tr>
        </tbody>
      </table>
    </AsyncState>
    <div class="flex items-center gap-2">
      <span class="text-sm text-neutral-500">{{ t('org-users.pageOf', { page, pages }) }}</span>
      <Button variant="ghost" :disabled="page <= 1" @click="write({ page: String(page - 1) })">{{
        t('org-users.prev')
      }}</Button>
      <Button
        variant="ghost"
        :disabled="page >= pages"
        @click="write({ page: String(page + 1) })"
        >{{ t('org-users.next') }}</Button
      >
    </div>
    <Sheet :open="adding" :title="t('org-users.add')" @close="adding = false">
      <div v-if="handed" class="space-y-3" role="status">
        <p>{{ t('org-users.handed', { name: handed.name }) }}</p>
        <p>{{ handed.email }}</p>
        <p class="font-mono text-base">{{ handed.password }}</p>
        <Button type="button" variant="ghost" @click="copyPassword(handed.password)">{{
          copied ? t('org-users.copied') : t('org-users.copyPassword')
        }}</Button>
        <p class="flex gap-3">
          <RouterLink class="underline" :to="`/org/users/${handed.id}`">{{
            t('org-users.openPerson')
          }}</RouterLink>
          <Button type="button" variant="ghost" @click="adding = false">{{
            t('org-users.done')
          }}</Button>
        </p>
      </div>
      <form v-else class="space-y-2" @submit.prevent="createUser">
        <Label>{{ t('org-users.name') }}</Label>
        <Input v-model="draft.name" name="name" required />
        <Label>{{ t('org-users.email') }}</Label>
        <Input v-model="draft.email" name="email" type="email" required />
        <Label>{{ t('org-users.password') }}</Label>
        <Input v-model="draft.password" name="password" required />
        <p class="text-sm text-neutral-600">{{ t('org-users.passwordHint') }}</p>
        <Button type="button" variant="ghost" @click="draft.password = suggestPassword()">{{
          t('org-users.suggest')
        }}</Button>
        <Label>{{ t('org-users.department') }}</Label>
        <select v-model="draft.departmentId" :aria-label="t('org-users.department')">
          <option value="">{{ t('org-users.noneDepartment') }}</option>
          <option
            v-for="item in departments.data.value?.items ?? []"
            :key="item.id"
            :value="item.id"
          >
            {{ item.name }}
          </option>
        </select>
        <Label>{{ t('org-users.job') }}</Label>
        <Input v-model="draft.jobTitle" name="job" />
        <Label>{{ t('org-users.phone') }}</Label>
        <Input v-model="draft.phone" name="phone" />
        <Label>{{ t('org-users.role') }}</Label>
        <select v-model="draft.globalRole" :aria-label="t('org-users.role')">
          <option value="user">{{ t('org-users.user') }}</option>
          <option value="manager">{{ t('org-users.manager') }}</option>
          <option value="admin">{{ t('org-users.admin') }}</option>
        </select>
        <Button type="submit">{{ t('org-users.submit') }}</Button>
      </form>
    </Sheet>
    <Dialog :open="batching" :title="t('org-users.batch')" @close="batching = false">
      <form class="space-y-2" @submit.prevent="submitBatch">
        <Label>{{ t('org-users.password') }}</Label>
        <Input v-model="batchPassword" name="batch-password" required />
        <p class="text-sm text-neutral-600">{{ t('org-users.passwordHint') }}</p>
        <Button type="button" variant="ghost" @click="batchPassword = suggestPassword()">{{
          t('org-users.suggest')
        }}</Button>
        <Label>{{ t('org-users.paste') }}</Label>
        <Textarea v-model="batchText" name="batch-text" rows="6" required />
        <Label>{{ t('org-users.file') }}</Label>
        <input type="file" accept=".csv,text/csv,text/plain" @change="readFile" />
        <Button type="submit">{{ t('org-users.submit') }}</Button>
        <ul>
          <li v-for="line in batchLines" :key="line.line">
            {{
              line.ok
                ? t('org-users.lineOk', { line: line.line })
                : `${t('org-users.lineBad', { line: line.line })} ${line.code ? t('errors.' + line.code) : ''}`
            }}
          </li>
        </ul>
      </form>
    </Dialog>
  </section>
</template>
