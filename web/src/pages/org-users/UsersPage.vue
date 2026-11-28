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

const { t } = useI18n()
const client = useQueryClient()
const route = useRoute()
const router = useRouter()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const formError = ref('')
const adding = ref(false)
const handed = ref<{ id: string; name: string; email: string; password: string } | null>(null)
const batching = ref(false)
const editing = ref(false)
const batchText = ref('')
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
  blankDraft()
  formError.value = ''
  adding.value = true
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

async function saveUser() {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: draft.value.id } },
        body: {
          name: draft.value.name,
          jobTitle: draft.value.jobTitle,
          phone: draft.value.phone,
          globalRole: draft.value.globalRole,
          departmentId: draft.value.departmentId,
          status: draft.value.status,
          password: draft.value.password || undefined,
        },
      }),
    )
    editing.value = false
    await refresh()
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function setStatus(id: string, next: string) {
  if (next === 'disabled' && !window.confirm(translate('org-users.confirmDisable'))) return
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: id } },
        body: { status: next },
      }),
    )
    await refresh()
  } catch (err) {
    formError.value = errorText(translate, err)
  }
}

async function unlock(id: string) {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: id } },
        body: { unlock: true },
      }),
    )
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

function openEdit(item: {
  id: string
  name: string
  email: string
  jobTitle?: string
  phone?: string
  globalRole?: string
  departmentId?: string
  status: string
}) {
  draft.value = {
    id: item.id,
    name: item.name,
    email: item.email,
    password: '',
    jobTitle: item.jobTitle ?? '',
    phone: item.phone ?? '',
    globalRole: item.globalRole || 'user',
    departmentId: item.departmentId ?? '',
    status: item.status,
  }
  editing.value = true
}
</script>

<template>
  <section class="space-y-4 p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-xl font-semibold">{{ t('org-users.title') }}</h1>
      <div v-if="canManage" class="flex gap-2">
        <Button @click="openAdd">{{ t('org-users.add') }}</Button>
        <Button variant="ghost" @click="batching = true">{{ t('org-users.batch') }}</Button>
      </div>
    </div>
    <form
      class="flex flex-wrap gap-2"
      @submit.prevent="write({ q, role, status, departmentId, page: '1' })"
    >
      <Input
        :model-value="q"
        name="q"
        :placeholder="t('org-users.search')"
        :aria-label="t('org-users.search')"
        @update:model-value="write({ q: String($event), page: '1' })"
      />
      <select
        :aria-label="t('org-users.department')"
        :value="departmentId"
        @change="write({ departmentId: ($event.target as HTMLSelectElement).value, page: '1' })"
      >
        <option value="">{{ t('org-users.any') }}</option>
        <option v-for="item in departments.data.value?.items ?? []" :key="item.id" :value="item.id">
          {{ item.name }}
        </option>
      </select>
      <select
        :aria-label="t('org-users.role')"
        :value="role"
        @change="write({ role: ($event.target as HTMLSelectElement).value, page: '1' })"
      >
        <option value="">{{ t('org-users.any') }}</option>
        <option value="admin">{{ t('org-users.admin') }}</option>
        <option value="manager">{{ t('org-users.manager') }}</option>
        <option value="user">{{ t('org-users.user') }}</option>
      </select>
      <select
        :aria-label="t('org-users.status')"
        :value="status"
        @change="write({ status: ($event.target as HTMLSelectElement).value, page: '1' })"
      >
        <option value="">{{ t('org-users.any') }}</option>
        <option value="active">{{ t('org-users.active') }}</option>
        <option value="disabled">{{ t('org-users.disabled') }}</option>
        <option value="locked">{{ t('org-users.locked') }}</option>
      </select>
    </form>
    <p v-if="formError" role="alert">{{ formError }}</p>
    <AsyncState
      :pending="users.isPending.value"
      :error="users.error.value"
      :empty="(users.data.value?.items.length ?? 0) === 0"
      @retry="users.refetch()"
    >
      <table class="w-full text-sm">
        <thead>
          <tr class="border-b text-left">
            <th>{{ t('org-users.name') }}</th>
            <th>{{ t('org-users.email') }}</th>
            <th>{{ t('org-users.department') }}</th>
            <th>{{ t('org-users.job') }}</th>
            <th>{{ t('org-users.role') }}</th>
            <th>{{ t('org-users.status') }}</th>
            <th>{{ t('org-users.lastLogin') }}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in users.data.value?.items ?? []" :key="item.id" class="border-b">
            <td>
              <RouterLink class="underline" :to="`/org/users/${item.id}`">{{
                item.name
              }}</RouterLink>
            </td>
            <td>{{ item.email }}</td>
            <td>{{ item.departmentName }}</td>
            <td>{{ item.jobTitle }}</td>
            <td>{{ t(`org-users.${item.globalRole || 'user'}`) }}</td>
            <td>{{ item.locked ? t('org-users.locked') : t(`org-users.${item.status}`) }}</td>
            <td>{{ showWhen(item.lastLoginAt) }}</td>
            <td v-if="canManage" class="space-x-2 text-right">
              <Button variant="ghost" @click="openEdit(item)">{{ t('org-users.edit') }}</Button>
              <Button v-if="item.locked" variant="ghost" @click="unlock(item.id)">{{
                t('org-users.unlock')
              }}</Button>
              <Button
                v-if="item.id !== me.data.value?.id && item.status === 'active'"
                variant="ghost"
                @click="setStatus(item.id, 'disabled')"
                >{{ t('org-users.disable') }}</Button
              >
              <Button
                v-if="item.status === 'disabled'"
                variant="ghost"
                @click="setStatus(item.id, 'active')"
                >{{ t('org-users.restore') }}</Button
              >
            </td>
          </tr>
        </tbody>
      </table>
    </AsyncState>
    <div class="flex gap-2">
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
        <Input v-model="draft.password" name="password" type="password" required />
        <Label>{{ t('org-users.department') }}</Label>
        <select v-model="draft.departmentId" :aria-label="t('org-users.department')">
          <option value="">{{ t('org-users.any') }}</option>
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
    <Sheet :open="editing" :title="t('org-users.edit')" @close="editing = false">
      <form class="space-y-2" @submit.prevent="saveUser">
        <Label>{{ t('org-users.name') }}</Label>
        <Input v-model="draft.name" name="edit-name" required />
        <Label>{{ t('org-users.department') }}</Label>
        <select v-model="draft.departmentId" :aria-label="t('org-users.department')">
          <option value="">{{ t('org-users.any') }}</option>
          <option
            v-for="item in departments.data.value?.items ?? []"
            :key="item.id"
            :value="item.id"
          >
            {{ item.name }}
          </option>
        </select>
        <Label>{{ t('org-users.job') }}</Label>
        <Input v-model="draft.jobTitle" name="edit-job" />
        <Label>{{ t('org-users.phone') }}</Label>
        <Input v-model="draft.phone" name="edit-phone" />
        <Label>{{ t('org-users.role') }}</Label>
        <select v-model="draft.globalRole" :aria-label="t('org-users.role')">
          <option value="user">{{ t('org-users.user') }}</option>
          <option value="manager">{{ t('org-users.manager') }}</option>
          <option value="admin">{{ t('org-users.admin') }}</option>
        </select>
        <Label>{{ t('org-users.reset') }}</Label>
        <Input v-model="draft.password" name="edit-password" type="password" />
        <Button type="submit">{{ t('org-users.save') }}</Button>
      </form>
    </Sheet>
    <Dialog :open="batching" :title="t('org-users.batch')" @close="batching = false">
      <form class="space-y-2" @submit.prevent="submitBatch">
        <Label>{{ t('org-users.password') }}</Label>
        <Input v-model="batchPassword" name="batch-password" type="password" required />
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
