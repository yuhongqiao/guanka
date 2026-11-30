<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { queryClient } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import { errorText, fieldMessage } from '@/lib/errors'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const me = useQuery({ queryKey: ['me'], queryFn: () => call(api.GET('/api/auth/me')) })
const canCreate = computed(
  () =>
    me.data.value?.isAdmin === true ||
    me.data.value?.globalRole === 'admin' ||
    me.data.value?.globalRole === 'manager',
)
const canOverview = canCreate
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const code = ref('')
const name = ref('')
const error = ref<unknown>(null)
const saving = ref(false)
const creating = ref(false)

const view = computed(() => (route.query.view === 'overview' ? 'overview' : 'mine'))
const layout = computed(() => (route.query.layout === 'table' ? 'table' : 'cards'))
const views = computed(() => {
  const items = [{ id: 'mine', label: t('nav.participating') }]
  if (canOverview.value) items.push({ id: 'overview', label: t('nav.overview') })
  return items
})

const {
  data: projects,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: ['projects'],
  queryFn: () => call(api.GET('/api/projects')),
})

function setView(next: string) {
  const query = { ...route.query }
  if (next === 'overview') query.view = 'overview'
  else delete query.view
  void router.replace({ query })
}

function setLayout(next: 'cards' | 'table') {
  const query = { ...route.query }
  if (next === 'table') query.layout = 'table'
  else delete query.layout
  void router.replace({ query })
}

async function create() {
  error.value = null
  saving.value = true
  try {
    await call(api.POST('/api/projects', { body: { code: code.value, name: name.value } }))
    code.value = ''
    name.value = ''
    creating.value = false
    await queryClient.invalidateQueries({ queryKey: ['projects'] })
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <ListPage
    :title="t('projects.title')"
    :total="projects?.total"
    :views="views"
    :view="view"
    @update:view="setView"
  >
    <template #actions>
      <template v-if="view === 'mine'">
        <Button variant="ghost" :aria-pressed="layout === 'cards'" @click="setLayout('cards')">
          {{ t('nav.cards') }}
        </Button>
        <Button variant="ghost" :aria-pressed="layout === 'table'" @click="setLayout('table')">
          {{ t('nav.table') }}
        </Button>
      </template>
      <Button v-if="canCreate" @click="creating = true">{{ t('projects.create') }}</Button>
    </template>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <div v-if="(projects?.items.length ?? 0) === 0" class="empty-next">
        <p>{{ view === 'overview' ? t('projects.overviewEmpty') : t('projects.empty') }}</p>
        <p>{{ canCreate ? t('projects.emptyAdmin') : t('projects.emptyUser') }}</p>
      </div>
      <template v-else-if="view === 'overview'">
        <p class="text-sm text-muted">{{ t('projects.overviewNote') }}</p>
        <div class="overflow-x-auto rounded-lg border border-line bg-white">
          <table class="w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('projects.name') }}</th>
                <th class="p-2">{{ t('projects.code') }}</th>
                <th class="p-2">{{ t('projects.owner') }}</th>
                <th class="p-2">{{ t('projects.phase') }}</th>
                <th class="p-2">{{ t('projects.role') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in projects?.items ?? []" :key="item.id" class="border-b">
                <td class="p-2">
                  <RouterLink :to="`/projects/${item.code}`">{{ item.name }}</RouterLink>
                </td>
                <td class="p-2 whitespace-nowrap">{{ item.code }}</td>
                <td class="p-2">{{ item.ownerName || t('states.none') }}</td>
                <td class="p-2">
                  {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
                </td>
                <td class="p-2">{{ item.myRole ? t(`role.${item.myRole}`) : t('states.none') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <div
        v-else-if="layout === 'table'"
        class="overflow-x-auto rounded-lg border border-line bg-white"
      >
        <table class="w-full text-sm">
          <thead>
            <tr class="border-b text-left">
              <th class="p-2">{{ t('projects.name') }}</th>
              <th class="p-2">{{ t('projects.code') }}</th>
              <th class="p-2">{{ t('projects.owner') }}</th>
              <th class="p-2">{{ t('projects.phase') }}</th>
              <th class="p-2">{{ t('projects.role') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in projects?.items ?? []" :key="item.id" class="border-b">
              <td class="p-2">
                <RouterLink :to="`/projects/${item.code}`">{{ item.name }}</RouterLink>
              </td>
              <td class="p-2 whitespace-nowrap">{{ item.code }}</td>
              <td class="p-2">{{ item.ownerName || t('states.none') }}</td>
              <td class="p-2">
                {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
              </td>
              <td class="p-2">{{ item.myRole ? t(`role.${item.myRole}`) : t('states.none') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <ul v-else class="grid gap-3 sm:grid-cols-2">
        <li v-for="item in projects?.items ?? []" :key="item.id">
          <RouterLink class="metric h-full" :to="`/projects/${item.code}`">
            <span class="block font-medium text-ink">{{ item.name }}</span>
            <span class="mt-1 block text-sm text-muted">{{ item.code }}</span>
            <span class="mt-3 block text-sm">
              <span class="text-muted">{{ t('projects.owner') }}</span>
              {{ item.ownerName || t('states.none') }}
            </span>
            <span class="block text-sm">
              <span class="text-muted">{{ t('projects.phase') }}</span>
              {{ item.currentPhase ? t(`phase.${item.currentPhase}`) : t('states.none') }}
            </span>
            <span v-if="item.myRole" class="mt-1 block text-xs text-muted">
              {{ t(`role.${item.myRole}`) }}
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
    <Sheet :open="creating" :title="t('projects.create')" @close="creating = false">
      <form class="grid gap-3" @submit.prevent="create">
        <div>
          <Label for="project-code">{{ t('projects.code') }}</Label>
          <Input id="project-code" v-model="code" class="mt-1" required />
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.code') }}</p>
        </div>
        <div>
          <Label for="project-name">{{ t('projects.name') }}</Label>
          <Input id="project-name" v-model="name" class="mt-1" required />
          <p class="text-sm text-danger">{{ fieldMessage(translate, error, 'body.name') }}</p>
        </div>
        <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
        <Button type="submit" :disabled="saving">{{ t('projects.create') }}</Button>
      </form>
    </Sheet>
  </ListPage>
</template>
