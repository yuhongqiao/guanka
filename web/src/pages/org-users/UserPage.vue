<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import { showWhen } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { suggestPassword } from '@/lib/password'

const route = useRoute()
const client = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const userId = computed(() => String(route.params.userId))
const projectCode = ref('')
const role = ref('developer')
const password = ref('')
const formError = ref('')
const editing = ref(false)
const resetNotice = ref('')
const resetPassword = ref('')
const resetOpen = ref(false)
const disableOpen = ref(false)
const leaving = ref<{ id: string; code: string; name: string; role: string } | null>(null)
const name = ref('')
const jobTitle = ref('')
const phone = ref('')
const departmentId = ref('')
const globalRole = ref('user')
const memberRole = reactive<Record<string, string>>({})

const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const departments = useQuery({
  queryKey: ['departments'],
  queryFn: () => call(api.GET('/api/departments')),
})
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
const hasRemoved = computed(() =>
  (memberships.data.value?.items ?? []).some((item) => item.status === 'disabled'),
)

watch(
  () => person.data.value,
  (value) => {
    if (!value) return
    name.value = value.name
    jobTitle.value = value.jobTitle ?? ''
    phone.value = value.phone ?? ''
    departmentId.value = value.departmentId ?? ''
    globalRole.value = value.globalRole || 'user'
  },
  { immediate: true },
)

watch(
  () => memberships.data.value?.items,
  (items) => {
    for (const item of items ?? []) memberRole[item.id] = memberRole[item.id] || item.role
  },
  { immediate: true },
)

async function refreshPerson() {
  await client.invalidateQueries({ queryKey: ['user', userId.value] })
  await client.invalidateQueries({ queryKey: ['users'] })
}

async function saveProfile() {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: userId.value } },
        body: {
          name: name.value,
          jobTitle: jobTitle.value,
          phone: phone.value,
          globalRole: globalRole.value,
          departmentId: departmentId.value,
        },
      }),
    )
    succeeded(translate('org-users.saved'))
    editing.value = false
    await refreshPerson()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function setStatus(next: string) {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: userId.value } },
        body: { status: next },
      }),
    )
    disableOpen.value = false
    succeeded(translate(next === 'active' ? 'org-users.restored' : 'org-users.disabledDone'))
    await refreshPerson()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function unlock() {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/users/{userId}', {
        params: { path: { userId: userId.value } },
        body: { unlock: true },
      }),
    )
    succeeded(translate('org-users.unlocked'))
    await refreshPerson()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function addProject() {
  formError.value = ''
  const account = person.data.value
  if (!account || !projectCode.value) return
  try {
    await call(
      api.POST('/api/projects/{project}/members', {
        params: { path: { project: projectCode.value } },
        body: {
          ...(account.username ? { username: account.username } : { email: account.email }),
          role: role.value,
        },
      }),
    )
    projectCode.value = ''
    succeeded(translate('org-users.joined'))
    await client.invalidateQueries({ queryKey: ['user-projects', userId.value] })
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function saveMember(item: { id: string; code: string; role: string; status: string }) {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/members/{memberId}', {
        params: { path: { project: item.code, memberId: item.id } },
        body: { role: memberRole[item.id] || item.role, status: item.status },
      }),
    )
    succeeded(translate('org-users.saved'))
    await client.invalidateQueries({ queryKey: ['user-projects', userId.value] })
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function confirmLeave() {
  const item = leaving.value
  if (!item) return
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/members/{memberId}', {
        params: { path: { project: item.code, memberId: item.id } },
        body: { role: memberRole[item.id] || item.role, status: 'disabled' },
      }),
    )
    leaving.value = null
    succeeded(translate('org-users.removed'))
    await client.invalidateQueries({ queryKey: ['user-projects', userId.value] })
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function returnMember(item: { id: string; code: string; role: string }) {
  formError.value = ''
  try {
    await call(
      api.PATCH('/api/projects/{project}/members/{memberId}', {
        params: { path: { project: item.code, memberId: item.id } },
        body: { role: memberRole[item.id] || item.role, status: 'active' },
      }),
    )
    succeeded(translate('org-users.restored'))
    await client.invalidateQueries({ queryKey: ['user-projects', userId.value] })
  } catch (err) {
    formError.value = plainError(translate, err)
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
    succeeded(translate('org-users.resetHint'))
    await refreshPerson()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}
</script>

<template>
  <AsyncState
    :pending="person.isPending.value"
    :error="person.error.value"
    missing-to="/org/users"
    :missing-label="t('org-users.missingBack')"
    @retry="person.refetch()"
  >
    <DetailPage
      v-if="person.data.value"
      :crumbs="[{ label: t('org-users.back'), to: '/org/users' }]"
    >
      <template #title>
        <h1 class="text-xl font-semibold text-ink">{{ person.data.value.name }}</h1>
        <p class="text-sm text-muted">
          {{ [person.data.value.username, person.data.value.email].filter(Boolean).join(' · ') }}
        </p>
        <div class="facts">
          <span class="pill">{{
            person.data.value.departmentName || t('org-users.noneDepartment')
          }}</span>
          <span v-if="person.data.value.jobTitle" class="pill">{{
            person.data.value.jobTitle
          }}</span>
          <span class="role-chip">{{
            t(`org-users.${person.data.value.globalRole || 'user'}`)
          }}</span>
          <span
            class="pill"
            :data-tone="person.data.value.locked ? 'lock' : person.data.value.status || 'active'"
            >{{
              person.data.value.locked
                ? t('org-users.locked')
                : t(`org-users.${person.data.value.status || 'active'}`)
            }}</span
          >
        </div>
      </template>
      <template v-if="canManage" #actions>
        <Button
          type="button"
          variant="ghost"
          @click="
            () => {
              formError = ''
              editing = true
            }
          "
          >{{ t('org-users.edit') }}</Button
        >
        <Button
          type="button"
          variant="ghost"
          @click="
            () => {
              formError = ''
              resetOpen = true
            }
          "
          >{{ t('org-users.reset') }}</Button
        >
        <Button v-if="person.data.value?.locked" type="button" variant="ghost" @click="unlock">{{
          t('org-users.unlock')
        }}</Button>
        <Button
          v-if="person.data.value?.status === 'disabled'"
          type="button"
          variant="ghost"
          @click="setStatus('active')"
          >{{ t('org-users.restore') }}</Button
        >
        <Button
          v-if="
            person.data.value?.id !== me.data.value?.id && person.data.value?.status === 'active'
          "
          type="button"
          class="quiet-danger"
          variant="ghost"
          @click="
            () => {
              formError = ''
              disableOpen = true
            }
          "
          >{{ t('org-users.disable') }}</Button
        >
      </template>
      <template #aside>
        <dl class="space-y-3 py-3 text-sm">
          <div>
            <dt class="text-muted">{{ t('org-users.department') }}</dt>
            <dd>{{ person.data.value.departmentName || t('org-users.noneDepartment') }}</dd>
          </div>
          <div v-if="person.data.value.lastLoginAt">
            <dt class="text-muted">{{ t('org-users.lastLogin') }}</dt>
            <dd>{{ showWhen(person.data.value.lastLoginAt, new Date(), t('time.yesterday')) }}</dd>
          </div>
        </dl>
      </template>
      <p v-if="person.data.value.mustChangePassword" class="banner banner-warn">
        {{ t('org-users.mustChange') }}
      </p>
      <p
        v-if="formError && !editing && !resetOpen && !disableOpen && leaving === null"
        class="banner banner-bad"
        role="alert"
      >
        {{ formError }}
      </p>

      <section class="rounded-lg border border-line bg-white p-5">
        <h2 class="mb-3 font-semibold">{{ t('org-users.projects') }}</h2>
        <p v-if="(memberships.data.value?.items.length ?? 0) === 0" class="text-sm text-muted">
          {{ canManage ? t('org-users.noProjects') : t('org-users.noProjectsAsk') }}
        </p>
        <div
          v-for="item in memberships.data.value?.items ?? []"
          :key="item.id"
          class="project-line"
        >
          <RouterLink :to="`/projects/${item.code}`">{{ item.name }} · {{ item.code }}</RouterLink>
          <select
            v-if="canManage"
            :name="`member-${item.code}`"
            :aria-label="t('org-users.projectRole')"
            :value="memberRole[item.id] || item.role"
            @change="memberRole[item.id] = ($event.target as HTMLSelectElement).value"
          >
            <option
              v-for="choice in ['manager', 'developer', 'tester', 'product', 'business', 'guest']"
              :key="choice"
              :value="choice"
            >
              {{ t(`role.${choice}`) }}
            </option>
          </select>
          <span v-else class="role-chip">{{ t(`role.${item.role}`) }}</span>
          <span class="pill" :data-tone="item.status">{{ t(`org-users.${item.status}`) }}</span>
          <span v-if="canManage" class="project-actions">
            <Button type="button" variant="ghost" @click="saveMember(item)">{{
              t('org-users.saveRole')
            }}</Button>
            <Button
              v-if="item.status === 'active'"
              type="button"
              class="quiet-danger"
              variant="ghost"
              @click="
                () => {
                  formError = ''
                  leaving = item
                }
              "
              >{{ t('org-users.removeProject') }}</Button
            >
            <Button v-else type="button" variant="ghost" @click="returnMember(item)">{{
              t('org-users.returnProject')
            }}</Button>
          </span>
        </div>
      </section>

      <form v-if="canManage" class="grid gap-4 rounded-lg border p-5" @submit.prevent="addProject">
        <h2 class="font-semibold">{{ t('org-users.addProject') }}</h2>
        <p v-if="projects.isPending.value" class="text-sm text-muted">
          {{ t('states.loading') }}
        </p>
        <p v-else-if="(projects.data.value?.items.length ?? 0) === 0" class="text-sm">
          {{ t('org-users.noProjectYet') }}
          <RouterLink to="/projects">{{ t('projects.title') }}</RouterLink>
        </p>
        <p v-else-if="available.length === 0" class="text-sm text-muted">
          {{ hasRemoved ? t('org-users.returnHint') : t('org-users.onEvery') }}
        </p>
        <div v-else class="join-grid">
          <label class="field">
            <span>{{ t('org-users.project') }}</span>
            <Select id="join-project" v-model="projectCode" name="project" required>
              <option value="">{{ t('org-users.pickProject') }}</option>
              <option v-for="item in available" :key="item.id" :value="item.code">
                {{ item.name }} · {{ item.code }}
              </option>
            </Select>
          </label>
          <label class="field">
            <span>{{ t('org-users.projectRole') }}</span>
            <Select id="join-role" v-model="role" name="role">
              <option
                v-for="item in ['manager', 'developer', 'tester', 'product', 'business', 'guest']"
                :key="item"
                :value="item"
              >
                {{ t(`role.${item}`) }}
              </option>
            </Select>
          </label>
          <Button type="submit">{{ t('org-users.addProject') }}</Button>
        </div>
      </form>
    </DetailPage>
  </AsyncState>

  <Sheet :open="editing" :title="t('org-users.edit')" @close="editing = false">
    <form id="edit-user" class="grid gap-4" @submit.prevent="saveProfile">
      <div class="field-grid">
        <label class="field">
          <span>{{ t('org-users.name') }}</span>
          <Input v-model="name" name="edit-name" required />
        </label>
        <label class="field">
          <span>{{ t('org-users.job') }}</span>
          <Input v-model="jobTitle" name="edit-job" />
        </label>
        <label class="field span-2">
          <span>{{ t('login.email') }}</span>
          <Input
            :model-value="
              [person.data.value?.username, person.data.value?.email].filter(Boolean).join(' · ')
            "
            name="edit-email"
            disabled
          />
          <p class="hint">{{ t('org-users.emailFixed') }}</p>
        </label>
        <label class="field">
          <span>{{ t('org-users.department') }}</span>
          <Select
            v-model="departmentId"
            name="edit-department"
            :aria-label="t('org-users.department')"
          >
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
          <span>{{ t('org-users.phone') }}</span>
          <Input v-model="phone" name="edit-phone" />
        </label>
        <label class="field">
          <span>{{ t('org-users.role') }}</span>
          <Select v-model="globalRole" name="edit-role" :aria-label="t('org-users.role')">
            <option value="user">{{ t('org-users.user') }}</option>
            <option value="manager">{{ t('org-users.manager') }}</option>
            <option value="admin">{{ t('org-users.admin') }}</option>
          </Select>
        </label>
      </div>
      <p v-if="formError" class="banner banner-bad" role="alert">{{ formError }}</p>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="editing = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-user">{{ t('actions.save') }}</Button>
    </template>
  </Sheet>

  <Dialog :open="resetOpen" :title="t('org-users.reset')" @close="resetOpen = false">
    <form v-if="!resetNotice" id="reset-password-form" class="space-y-2" @submit.prevent="reset">
      <p class="text-sm text-muted">{{ t('org-users.passwordHint') }}</p>
      <Label for="reset-password">{{ t('org-users.password') }}</Label>
      <Input id="reset-password" v-model="password" name="reset-password" required />
      <Button type="button" variant="ghost" @click="password = suggestPassword()">{{
        t('org-users.suggest')
      }}</Button>
      <p v-if="formError" class="banner banner-bad" role="alert">{{ formError }}</p>
    </form>
    <div v-else class="space-y-2" role="status">
      <p>{{ resetNotice }}</p>
      <p class="font-mono text-base">{{ resetPassword }}</p>
    </div>
    <template #footer>
      <Button v-if="resetNotice" type="button" @click="resetOpen = false">{{
        t('org-users.done')
      }}</Button>
      <template v-else>
        <Button variant="ghost" type="button" @click="resetOpen = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="reset-password-form">{{ t('org-users.reset') }}</Button>
      </template>
    </template>
  </Dialog>

  <Dialog
    :open="disableOpen"
    :title="t('org-users.disableAsk', { name: person.data.value?.name ?? '' })"
    @close="disableOpen = false"
  >
    <p>{{ t('org-users.disableHint') }}</p>
    <p v-if="formError" class="banner banner-bad" role="alert">{{ formError }}</p>
    <template #footer>
      <Button type="button" variant="danger" @click="setStatus('disabled')">{{
        t('org-users.disable')
      }}</Button>
      <Button type="button" variant="ghost" @click="disableOpen = false">{{
        t('actions.cancel')
      }}</Button>
    </template>
  </Dialog>

  <Dialog
    :open="leaving !== null"
    :title="
      t('org-users.removeAsk', {
        name: person.data.value?.name ?? '',
        project: leaving?.name ?? '',
      })
    "
    @close="leaving = null"
  >
    <p>{{ t('org-users.removeHint') }}</p>
    <p v-if="formError" class="banner banner-bad" role="alert">{{ formError }}</p>
    <template #footer>
      <Button type="button" variant="danger" @click="confirmLeave">{{
        t('org-users.removeProject')
      }}</Button>
      <Button type="button" variant="ghost" @click="leaving = null">{{
        t('actions.cancel')
      }}</Button>
    </template>
  </Dialog>
</template>
