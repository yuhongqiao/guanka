<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import { plainError } from '@/lib/errors'
import { projectWritable } from '@/lib/phases'
import { sprintCodeAndName } from '@/lib/sprintLabel'
import { succeeded } from '@/lib/toast'

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const creating = ref(false)
const name = ref('')
const goal = ref('')
const version = ref('')
const startsOn = ref('')
const endsOn = ref('')

const { data: info } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const {
  data: sprints,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'sprints']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/sprints', { params: { path: { project: project.value } } }),
    ),
})
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})
const manager = computed(
  () => projectWritable(info.value?.status) && info.value?.myRole === 'manager',
)
const { data: methodology } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'methodology']),
  enabled: manager,
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/settings/methodology', {
        params: { path: { project: project.value } },
      }),
    ),
})
const openVersions = computed(() =>
  (versions.value?.items ?? []).filter((item) => item.status === 'open'),
)

watch(openVersions, (items) => {
  if (!creating.value) return
  if (!items.some((item) => item.code === version.value)) version.value = items[0]?.code ?? ''
})

function openCreate() {
  version.value = openVersions.value[0]?.code ?? ''
  creating.value = true
}
const groups = computed(() => {
  const grouped = new Map<string, NonNullable<typeof sprints.value>['items']>()
  for (const item of sprints.value?.items ?? []) {
    grouped.set(item.version, [...(grouped.get(item.version) ?? []), item])
  }
  return [...grouped.entries()]
})

async function create() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/sprints', {
        params: { path: { project: project.value } },
        body: {
          name: name.value,
          goal: goal.value || undefined,
          version: version.value || undefined,
          startsOn: startsOn.value || undefined,
          endsOn: endsOn.value || undefined,
        },
      }),
    )
    name.value = ''
    goal.value = ''
    startsOn.value = ''
    endsOn.value = ''
    creating.value = false
    succeeded(translate('sprints.created'))
    await invalidateProject(project.value)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('sprints.title')" :total="sprints?.total">
    <template #actions>
      <Button v-if="manager" @click="openCreate">{{ t('sprints.create') }}</Button>
    </template>
    <Alert v-if="error && !creating">{{ plainError(translate, error) }}</Alert>
    <Sheet :open="creating" :title="t('sprints.create')" @close="creating = false">
      <form id="create-sprint" class="grid gap-3" @submit.prevent="create">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <div>
          <Label for="sprint-version">{{ t('sprints.version') }}</Label>
          <Select id="sprint-version" v-model="version" name="version" class="mt-1" required>
            <option v-for="item in openVersions" :key="item.id" :value="item.code">
              {{ item.code }}
            </option>
          </Select>
        </div>
        <div>
          <Label for="sprint-name">{{ t('sprints.name') }}</Label>
          <Input id="sprint-name" v-model="name" name="name" class="mt-1" required />
        </div>
        <div class="md:col-span-2">
          <Label for="sprint-goal">{{ t('sprints.goal') }}</Label>
          <Input id="sprint-goal" v-model="goal" name="goal" class="mt-1" />
        </div>
        <div>
          <Label for="sprint-start">{{ t('sprints.start') }}</Label>
          <Input id="sprint-start" v-model="startsOn" name="starts" type="date" class="mt-1" />
        </div>
        <div>
          <Label for="sprint-end">{{ t('sprints.end') }}</Label>
          <Input id="sprint-end" v-model="endsOn" name="ends" type="date" class="mt-1" />
        </div>
        <p
          v-if="methodology?.sprintDays"
          class="text-sm text-muted md:col-span-2"
          data-testid="sprint-dates-hint"
        >
          {{ t('sprints.datesHint', { days: methodology.sprintDays }) }}
        </p>
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="creating = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="create-sprint" :disabled="!version">{{
          t('sprints.create')
        }}</Button>
      </template>
    </Sheet>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <EmptyState v-if="(sprints?.items.length ?? 0) === 0">
        <p>{{ projectWritable(info?.status) ? t('sprints.empty') : t('sprints.emptyQuiet') }}</p>
        <Button v-if="manager" @click="openCreate">{{ t('sprints.create') }}</Button>
      </EmptyState>
      <div v-for="[versionCode, items] in groups" :key="versionCode" class="space-y-2">
        <h2 class="text-sm font-medium text-muted">{{ versionCode }}</h2>
        <div class="overflow-x-auto rounded-lg border border-line bg-white">
          <table class="list-table w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th data-primary class="primary head-wrap p-2">{{ t('sprints.colName') }}</th>
                <th class="fit p-2">{{ t('sprints.dates') }}</th>
                <th class="fit p-2">{{ t('sprints.status') }}</th>
                <th class="fit p-2">{{ t('sprints.colProgress') }}</th>
                <th class="fit head-wrap p-2">{{ t('sprints.colHours') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in items" :key="item.id" class="border-b">
                <td class="primary p-2">
                  <RouterLink
                    class="cell-clip font-medium text-primary"
                    :title="sprintCodeAndName(item.code, item.name)"
                    :to="`/projects/${project}/sprints/${item.id}`"
                  >
                    {{ sprintCodeAndName(item.code, item.name) }}
                  </RouterLink>
                  <p v-if="item.goal" class="cell-clip text-muted" :title="item.goal">
                    {{ item.goal }}
                  </p>
                </td>
                <td class="fit p-2">
                  <span class="cell-fit">{{ item.startsOn }} – {{ item.endsOn }}</span>
                </td>
                <td class="fit p-2">
                  <span class="status" :data-status="item.status">{{
                    t(`sprints.${item.status}`)
                  }}</span>
                </td>
                <td class="fit p-2">
                  {{ t('sprints.progress', { done: item.done, total: item.total }) }}
                </td>
                <td class="fit p-2">
                  <span class="cell-fit">{{
                    t('sprints.hours', { hours: item.estimateHours })
                  }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </AsyncState>
  </ListPage>
</template>
