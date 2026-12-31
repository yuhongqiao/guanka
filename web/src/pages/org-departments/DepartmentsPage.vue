<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import { confirm } from '@/lib/confirm'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

type Dept = {
  id: string
  name: string
  parentId?: string
  leaderId?: string
  leaderName?: string
  sortOrder: number
  userCount: number
}

const { t } = useI18n()
const client = useQueryClient()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const selected = ref('')
const creating = ref(false)
const formError = ref('')
const name = ref('')
const parentId = ref('')
const leaderId = ref('')
const sortOrder = ref('0')

const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const canManage = computed(
  () => me.data.value?.isAdmin === true || me.data.value?.globalRole === 'admin',
)
const departments = useQuery({
  queryKey: ['departments'],
  queryFn: () => call(api.GET('/api/departments')),
})
const users = useQuery({
  queryKey: ['users', 'leaders'],
  queryFn: () => call(api.GET('/api/users', { params: { query: { limit: '200', offset: '0' } } })),
})
const members = useQuery({
  queryKey: computed(() => ['departments', selected.value, 'members']),
  enabled: computed(() => selected.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/departments/{departmentId}/members', {
        params: { path: { departmentId: selected.value } },
      }),
    ),
})

const flat = computed(() => {
  const items = (departments.data.value?.items ?? []) as Dept[]
  const walk = (parent: string, depth: number): { item: Dept; depth: number }[] =>
    items
      .filter((item) => (item.parentId ?? '') === parent)
      .flatMap((item) => [{ item, depth }, ...walk(item.id, depth + 1)])
  return walk('', 0)
})
const current = computed(() => flat.value.find((row) => row.item.id === selected.value)?.item)
const hasChild = computed(() =>
  (departments.data.value?.items ?? []).some((item) => item.parentId === selected.value),
)

watch(current, (item) => {
  if (!item || creating.value) return
  name.value = item.name
  parentId.value = item.parentId ?? ''
  leaderId.value = item.leaderId ?? ''
  sortOrder.value = String(item.sortOrder)
})

function startCreate(parent = '') {
  creating.value = true
  selected.value = parent
  name.value = ''
  parentId.value = parent
  leaderId.value = ''
  sortOrder.value = '0'
}

async function refresh() {
  await client.invalidateQueries({ queryKey: ['departments'] })
}

async function save() {
  if (!canManage.value) return
  formError.value = ''
  const body = {
    name: name.value,
    parentId: parentId.value,
    leaderId: leaderId.value,
    sortOrder: Number(sortOrder.value) || 0,
  }
  try {
    if (creating.value) {
      const created = await call(api.POST('/api/departments', { body }))
      selected.value = created.id
      creating.value = false
      succeeded(translate('org-departments.created'))
    } else if (selected.value) {
      await call(
        api.PATCH('/api/departments/{departmentId}', {
          params: { path: { departmentId: selected.value } },
          body,
        }),
      )
      succeeded(translate('actions.saved'))
    }
    await refresh()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}

async function remove() {
  if (!canManage.value || !selected.value) return
  const ok = await confirm({
    title: translate('org-departments.confirm', { name: current.value?.name || name.value }),
    body: translate('org-departments.confirmBody'),
    action: translate('org-departments.remove'),
    danger: true,
  })
  if (!ok) return
  formError.value = ''
  try {
    await call(
      api.DELETE('/api/departments/{departmentId}', {
        params: { path: { departmentId: selected.value } },
      }),
    )
    selected.value = ''
    creating.value = false
    succeeded(translate('org-departments.removed'))
    await refresh()
  } catch (err) {
    formError.value = plainError(translate, err)
  }
}
</script>

<template>
  <ListPage :title="t('org-departments.title')" :total="departments.data.value?.items.length">
    <template v-if="canManage" #actions>
      <Button @click="startCreate()">{{ t('org-departments.create') }}</Button>
    </template>
    <AsyncState
      :pending="departments.isPending.value"
      :error="departments.error.value"
      :empty="flat.length === 0"
      @retry="departments.refetch()"
    >
      <template #empty>
        <p>{{ canManage ? t('org-departments.empty') : t('org-departments.emptyAsk') }}</p>
        <Button v-if="canManage" @click="startCreate()">{{ t('org-departments.create') }}</Button>
      </template>
      <div class="overflow-x-auto rounded-lg border border-line bg-white">
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2">{{ t('org-departments.name') }}</th>
              <th class="p-2">{{ t('org-departments.leader') }}</th>
              <th class="p-2">{{ t('org-departments.count') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in flat" :key="row.item.id" class="border-b">
              <td class="p-2">
                <button
                  type="button"
                  class="cell-clip text-left"
                  :style="{ paddingLeft: `${row.depth * 16}px` }"
                  :title="row.item.name"
                  :aria-current="row.item.id === selected ? 'true' : undefined"
                  @click="
                    () => {
                      creating = false
                      selected = row.item.id
                    }
                  "
                >
                  {{ row.item.name }}
                </button>
              </td>
              <td class="p-2">
                <span class="cell-clip" :title="row.item.leaderName || undefined">{{
                  row.item.leaderName || t('org-departments.none')
                }}</span>
              </td>
              <td class="p-2">{{ t('org-departments.people', { count: row.item.userCount }) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </AsyncState>
    <Sheet
      :open="creating || Boolean(current)"
      :title="creating ? String(t('org-departments.create')) : String(t('org-departments.edit'))"
      @close="
        () => {
          creating = false
          selected = ''
        }
      "
    >
      <form
        v-if="creating || current"
        id="department-form"
        class="max-w-lg space-y-3"
        @submit.prevent="save"
      >
        <Label for="department-name">{{ t('org-departments.name') }}</Label>
        <Input id="department-name" v-model="name" name="name" required />
        <Label for="department-parent">{{ t('org-departments.parent') }}</Label>
        <Select id="department-parent" v-model="parentId" :aria-label="t('org-departments.parent')">
          <option value="">{{ t('states.notSet') }}</option>
          <option
            v-for="row in flat.filter((item) => item.item.id !== selected)"
            :key="row.item.id"
            :value="row.item.id"
          >
            {{ row.item.name }}
          </option>
        </Select>
        <Label for="department-leader">{{ t('org-departments.leader') }}</Label>
        <Select id="department-leader" v-model="leaderId" :aria-label="t('org-departments.leader')">
          <option value="">{{ t('states.notSet') }}</option>
          <option
            v-for="person in users.data.value?.items ?? []"
            :key="person.id"
            :value="person.id"
          >
            {{ person.name }}
          </option>
        </Select>
        <Label for="department-sort">{{ t('org-departments.sort') }}</Label>
        <Input id="department-sort" v-model="sortOrder" name="sort" type="number" />
        <p v-if="formError" role="alert">{{ formError }}</p>
        <h3 class="pt-4 font-medium">{{ t('org-departments.members') }}</h3>
        <p v-if="!creating && (members.data.value?.items.length ?? 0) === 0">
          {{ canManage ? t('org-departments.emptyMembers') : t('org-departments.emptyMembersAsk') }}
          <RouterLink v-if="canManage" to="/org/users">{{
            t('org-departments.addPerson')
          }}</RouterLink>
        </p>
        <ul v-else-if="!creating">
          <li v-for="person in members.data.value?.items ?? []" :key="person.id">
            <RouterLink class="underline" :to="`/org/users/${person.id}`">{{
              person.name
            }}</RouterLink>
            {{ person.username || person.email }}
          </li>
        </ul>
      </form>
      <template v-if="canManage" #footer>
        <Button
          v-if="!creating && current && current.userCount === 0 && !hasChild"
          type="button"
          variant="danger"
          @click="remove"
          >{{ t('org-departments.remove') }}</Button
        >
        <Button
          v-if="!creating && current"
          type="button"
          variant="ghost"
          @click="startCreate(current.id)"
        >
          {{ t('org-departments.child') }}
        </Button>
        <Button
          variant="ghost"
          type="button"
          @click="
            () => {
              creating = false
              selected = ''
            }
          "
          >{{ t('actions.cancel') }}</Button
        >
        <Button type="submit" form="department-form">{{
          creating ? t('org-departments.create') : t('org-departments.save')
        }}</Button>
      </template>
    </Sheet>
  </ListPage>
</template>
