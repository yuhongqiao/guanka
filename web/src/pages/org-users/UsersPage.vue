<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call, ApiError } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import { useListPaging } from '@/lib/work-list'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { suggestPassword } from '@/lib/password'

const { t } = useI18n()
const client = useQueryClient()
const route = useRoute()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const formError = ref('')
const adding = ref(false)
const handed = ref<{ id: string; name: string; login: string; password: string } | null>(null)
const batching = ref(false)
const batchDone = ref(false)
const batchText = ref('')
const copied = ref(false)
const batchPassword = ref('')
const batchLines = ref<
  { line: number; username?: string; email?: string; ok: boolean; code?: string }[]
>([])
const batchOk = computed(() => batchLines.value.filter((line) => line.ok).length)
const batchBad = computed(() => batchLines.value.length - batchOk.value)
const draft = ref({
  id: '',
  name: '',
  username: '',
  email: '',
  password: '',
  jobTitle: '',
  phone: '',
  globalRole: 'user',
  departmentId: '',
  status: 'active',
})

const { offset, pageSize, setOffset, setQuery: write } = useListPaging()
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
    offset.value,
    pageSize.value,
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
            limit: String(pageSize.value),
            offset: String(offset.value),
            q: q.value,
            role: role.value,
            status: status.value,
            departmentId: departmentId.value,
          },
        },
      }),
    ),
})

const filtered = computed(
  () => q.value !== '' || role.value !== '' || status.value !== '' || departmentId.value !== '',
)
const canManage = computed(
  () => me.data.value?.isAdmin === true || me.data.value?.globalRole === 'admin',
)

async function refresh() {
  await client.invalidateQueries({ queryKey: ['users'] })
}

function blankDraft() {
  draft.value = {
    id: '',
    name: '',
    username: '',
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
          username: draft.value.username,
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
      login: created.username || created.email,
      password,
    }
    succeeded(translate('org-users.added'))
    await refresh()
  } catch (err) {
    formError.value =
      err instanceof ApiError && err.code === 'ALREADY_EXISTS'
        ? t('account.taken')
        : plainError(translate, err)
  }
}

function batchReason(code: string | undefined) {
  if (code === 'BAD_LINE') return String(t('org-users.badLine'))
  if (code === 'DEPARTMENT_NOT_FOUND') return String(t('org-users.departmentMissing'))
  if (code === 'DEPARTMENT_AMBIGUOUS') return String(t('org-users.departmentAmbiguous'))
  if (code) {
    const key = `errors.${code}`
    const text = String(t(key))
    return text === key ? String(t('errors.UNKNOWN', { code })) : text
  }
  return String(t('org-users.lineFailed'))
}

function batchLineText(line: {
  line: number
  username?: string
  email?: string
  ok: boolean
  code?: string
}) {
  const reason = batchReason(line.code)
  const login = line.username || line.email
  if (line.ok) {
    return login
      ? t('org-users.lineOk', { line: line.line, email: login })
      : t('org-users.lineOkBare', { line: line.line })
  }
  return login
    ? t('org-users.lineBad', { line: line.line, email: login, reason })
    : t('org-users.lineBadBare', { line: line.line, reason })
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
    batchDone.value = true
    succeeded(translate('org-users.batched'))
    await refresh()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

function openBatch() {
  batchDone.value = false
  batchText.value = ''
  batchPassword.value = ''
  batchLines.value = []
  formError.value = ''
  batching.value = true
}

function anotherBatch() {
  batchDone.value = false
  batchText.value = ''
  batchPassword.value = ''
  batchLines.value = []
  formError.value = ''
}

async function readFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  batchText.value = await file.text()
}
</script>

<template>
  <ListPage :title="t('org-users.title')" :total="users.data.value?.total">
    <p class="text-sm text-muted">{{ t('org-users.lead') }}</p>
    <template v-if="canManage" #actions>
      <Button variant="ghost" @click="openBatch">{{ t('org-users.batch') }}</Button>
      <Button @click="openAdd">{{ t('org-users.add') }}</Button>
    </template>
    <template #filters>
      <FilterBar
        :clearable="filtered"
        @clear="
          write({ q: undefined, role: undefined, status: undefined, departmentId: undefined })
        "
      >
        <SearchField
          :model-value="q"
          :label="t('org-users.search')"
          @search="write({ q: $event || undefined })"
        />
        <select
          :aria-label="t('org-users.department')"
          :value="departmentId"
          @change="write({ departmentId: ($event.target as HTMLSelectElement).value || undefined })"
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
        <select
          :aria-label="t('org-users.role')"
          :value="role"
          @change="write({ role: ($event.target as HTMLSelectElement).value || undefined })"
        >
          <option value="">{{ t('org-users.anyRole') }}</option>
          <option value="admin">{{ t('org-users.admin') }}</option>
          <option value="manager">{{ t('org-users.manager') }}</option>
          <option value="user">{{ t('org-users.user') }}</option>
        </select>
        <select
          :aria-label="t('org-users.status')"
          :value="status"
          @change="write({ status: ($event.target as HTMLSelectElement).value || undefined })"
        >
          <option value="">{{ t('org-users.anyStatus') }}</option>
          <option value="active">{{ t('org-users.active') }}</option>
          <option value="disabled">{{ t('org-users.disabled') }}</option>
          <option value="locked">{{ t('org-users.locked') }}</option>
        </select>
      </FilterBar>
    </template>
    <AsyncState
      :pending="users.isPending.value"
      :error="users.error.value"
      :empty="!filtered && (users.data.value?.items.length ?? 0) === 0"
      @retry="users.refetch()"
    >
      <template #empty>
        <p>{{ canManage ? t('org-users.empty') : t('org-users.emptyAsk') }}</p>
        <Button v-if="canManage" @click="openAdd">{{ t('org-users.add') }}</Button>
      </template>
      <div class="person-list rounded-lg border">
        <EmptyState v-if="filtered && (users.data.value?.items.length ?? 0) === 0" class="m-4">
          <p>{{ t('org-users.noMatch') }}</p>
          <Button
            type="button"
            variant="ghost"
            @click="
              write({ q: undefined, role: undefined, status: undefined, departmentId: undefined })
            "
            >{{ t('org-users.clear') }}</Button
          >
        </EmptyState>
        <RouterLink
          v-for="item in filtered && (users.data.value?.items.length ?? 0) === 0
            ? []
            : (users.data.value?.items ?? [])"
          :key="item.id"
          class="person-row"
          :to="`/org/users/${item.id}`"
        >
          <span class="person-mark">{{ item.name.slice(0, 1) }}</span>
          <span class="person-id">
            <span class="person-name">{{ item.name }}</span>
            <span class="person-mail">{{
              [item.username, item.email].filter(Boolean).join(' · ')
            }}</span>
          </span>
          <span class="person-meta">{{
            [item.departmentName, item.jobTitle].filter(Boolean).join(' · ')
          }}</span>
          <span class="role-chip">{{ t(`org-users.${item.globalRole || 'user'}`) }}</span>
          <span class="pill" :data-tone="item.locked ? 'lock' : item.status">{{
            item.locked ? t('org-users.locked') : t(`org-users.${item.status}`)
          }}</span>
          <span v-if="item.lastLoginAt" class="person-when whitespace-nowrap"
            >{{ t('org-users.lastLogin') }}
            {{ showWhen(item.lastLoginAt, new Date(), t('time.yesterday')) }}</span
          >
        </RouterLink>
      </div>
    </AsyncState>
    <ListPager
      :offset="offset"
      :total="users.data.value?.total"
      :page-size="pageSize"
      @update:offset="setOffset"
    />
    <Sheet :open="adding" :title="t('org-users.add')" @close="adding = false">
      <div v-if="handed" class="grid gap-3" role="status">
        <p>{{ t('org-users.handed', { name: handed.name }) }}</p>
        <p class="text-sm text-muted">{{ handed.login }}</p>
        <div class="secret-box">
          <span>{{ handed.password }}</span>
          <Button type="button" variant="ghost" @click="copyPassword(handed.password)">{{
            copied ? t('org-users.copied') : t('org-users.copyPassword')
          }}</Button>
        </div>
        <RouterLink class="go-person" :to="`/org/users/${handed.id}`">{{
          t('org-users.openPerson')
        }}</RouterLink>
      </div>
      <form v-else id="add-user" class="grid gap-3" @submit.prevent="createUser">
        <p v-if="formError" class="banner banner-bad" role="alert">{{ formError }}</p>
        <label class="field">
          <span>{{ t('org-users.name') }}</span>
          <Input v-model="draft.name" name="name" required />
        </label>
        <label class="field">
          <span>{{ t('account.username') }}</span>
          <Input
            v-model="draft.username"
            name="username"
            maxlength="32"
            autocomplete="off"
            :required="!draft.email.trim()"
          />
          <span class="hint">{{ t('account.usernameHint') }}</span>
        </label>
        <label class="field">
          <span>{{ t('account.emailOptional') }}</span>
          <Input v-model="draft.email" name="email" type="email" />
          <span class="hint">{{ t('account.either') }}</span>
        </label>
        <div class="field">
          <Label for="add-password">{{ t('org-users.password') }}</Label>
          <div class="secret-row">
            <Input id="add-password" v-model="draft.password" name="password" required />
            <Button type="button" variant="ghost" @click="draft.password = suggestPassword()">{{
              t('org-users.suggest')
            }}</Button>
          </div>
          <p class="hint">{{ t('org-users.passwordHint') }}</p>
        </div>
        <label class="field">
          <span>{{ t('org-users.department') }}</span>
          <Select v-model="draft.departmentId" :aria-label="t('org-users.department')">
            <option value="">{{ t('states.notSet') }}</option>
            <option
              v-for="item in departments.data.value?.items ?? []"
              :key="item.id"
              :value="item.id"
            >
              {{ item.name }}
            </option>
          </Select>
        </label>
        <label class="field">
          <span>{{ t('org-users.job') }}</span>
          <Input v-model="draft.jobTitle" name="job" />
        </label>
        <label class="field">
          <span>{{ t('org-users.phone') }}</span>
          <Input v-model="draft.phone" name="phone" />
        </label>
        <label class="field">
          <span>{{ t('org-users.role') }}</span>
          <Select v-model="draft.globalRole" :aria-label="t('org-users.role')">
            <option value="user">{{ t('org-users.user') }}</option>
            <option value="manager">{{ t('org-users.manager') }}</option>
            <option value="admin">{{ t('org-users.admin') }}</option>
          </Select>
        </label>
      </form>
      <template #footer>
        <Button v-if="handed" type="button" @click="adding = false">{{
          t('org-users.done')
        }}</Button>
        <template v-else>
          <Button variant="ghost" type="button" @click="adding = false">{{
            t('actions.cancel')
          }}</Button>
          <Button type="submit" form="add-user">{{ t('org-users.add') }}</Button>
        </template>
      </template>
    </Sheet>
    <Dialog :open="batching" :title="t('org-users.batch')" @close="batching = false">
      <form v-if="!batchDone" id="batch-users" class="grid gap-3" @submit.prevent="submitBatch">
        <div class="field">
          <Label for="batch-password">{{ t('org-users.password') }}</Label>
          <div class="secret-row">
            <Input id="batch-password" v-model="batchPassword" name="batch-password" required />
            <Button type="button" variant="ghost" @click="batchPassword = suggestPassword()">{{
              t('org-users.suggest')
            }}</Button>
          </div>
          <p class="hint">{{ t('org-users.passwordHint') }}</p>
        </div>
        <div class="field">
          <Label for="batch-text">{{ t('org-users.paste') }}</Label>
          <Textarea
            id="batch-text"
            v-model="batchText"
            name="batch-text"
            :placeholder="t('org-users.batchExample')"
            rows="6"
            required
          />
        </div>
        <div class="field">
          <Label for="batch-file">{{ t('org-users.file') }}</Label>
          <input id="batch-file" type="file" accept=".csv,text/csv,text/plain" @change="readFile" />
        </div>
        <p v-if="formError" role="alert">{{ formError }}</p>
      </form>
      <div v-else>
        <p data-testid="batch-summary">
          {{ t('org-users.batchSummary', { ok: batchOk, bad: batchBad }) }}
        </p>
        <ul class="mt-2 space-y-1 text-sm">
          <li v-for="line in batchLines" :key="line.line">
            {{ batchLineText(line) }}
          </li>
        </ul>
      </div>
      <template #footer>
        <template v-if="batchDone">
          <Button variant="ghost" type="button" @click="anotherBatch">{{
            t('org-users.batchAgain')
          }}</Button>
          <Button type="button" @click="batching = false">{{ t('org-users.done') }}</Button>
        </template>
        <template v-else>
          <Button variant="ghost" type="button" @click="batching = false">{{
            t('actions.cancel')
          }}</Button>
          <Button type="submit" form="batch-users">{{ t('org-users.batch') }}</Button>
        </template>
      </template>
    </Dialog>
  </ListPage>
</template>
