<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, call, postKeepalive } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import EmptyState from '@/components/EmptyState.vue'
import ListPager from '@/components/ListPager.vue'
import SearchField from '@/components/SearchField.vue'
import ListPage from '@/components/templates/ListPage.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { listOffset, pagerState } from '@/lib/list-query'
import { projectWritable } from '@/lib/phases'
import { defer, succeeded } from '@/lib/toast'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const pageSize = 20
const formError = ref('')
const view = computed(() => (route.query.view === 'decisions' ? 'decisions' : 'blockers'))
const q = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const offset = computed(() => listOffset(route.query.offset))
const searchLabel = computed(() =>
  view.value === 'decisions' ? t('blockers.searchDecisions') : t('blockers.searchBlockers'),
)

function setQuery(patch: Record<string, string | undefined>, resetOffset = true) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  if (resetOffset) delete next.offset
  void router.replace({ query: next })
}

function setOffset(next: number) {
  setQuery({ offset: next > 0 ? String(next) : undefined }, false)
}
const reporting = ref(false)
const deciding = ref(false)
const blockerViews = computed(() => [
  { id: 'blockers', label: t('blockers.tab') },
  { id: 'decisions', label: t('blockers.decisions') },
])
const summary = ref('')
const waiting = ref('')
const requirements = ref('')
const decisionSummary = ref('')
const decisionReason = ref('')
const decisionImpact = ref('')
const dependencyStatuses = ['waiting', 'received', 'developing', 'integrating', 'done', 'wont']

function dependencyStatusLabel(status?: string) {
  if (!status) return ''
  return dependencyStatuses.includes(status) ? t(`dependencies.statusValue.${status}`) : status
}

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const writable = computed(() => projectWritable(projectInfo.value?.status))
const blockers = useQuery({
  queryKey: computed(() => ['projects', project.value, 'blockers']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/blockers', { params: { path: { project: project.value } } }),
    ),
})
const decisions = useQuery({
  queryKey: computed(() => ['projects', project.value, 'decisions', q.value, offset.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/decisions', {
        params: {
          path: { project: project.value },
          query: {
            limit: String(pageSize),
            offset: offset.value ? String(offset.value) : undefined,
            q: q.value || undefined,
          },
        },
      }),
    ),
})

const hiding = ref<string[]>([])
const blockerItems = computed(() => {
  const needle = q.value.trim().toLowerCase()
  return (blockers.data.value?.items ?? []).filter((item) => {
    if (hiding.value.includes(item.id)) return false
    if (!needle) return true
    return (
      item.summary.toLowerCase().includes(needle) || item.waitingOn.toLowerCase().includes(needle)
    )
  })
})
const pending = computed(() => blockers.isPending.value || decisions.isPending.value)
const pager = computed(() => pagerState(offset.value, decisions.data.value?.total, pageSize))
const loadError = computed(() => blockers.error.value ?? decisions.error.value)

async function report() {
  formError.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/blockers', {
        params: { path: { project: project.value } },
        body: {
          summary: summary.value,
          ...(waiting.value ? { waitingOn: waiting.value } : {}),
          requirements: requirements.value
            .split('\n')
            .map((line) => line.trim())
            .filter(Boolean),
        },
      }),
    )
    summary.value = ''
    waiting.value = ''
    requirements.value = ''
    reporting.value = false
    succeeded(String(t('blockers.reported')))
    await invalidateProject(project.value)
  } catch (err) {
    formError.value = plainError((key, values) => String(t(key, values ?? {})), err)
  }
}

async function clear(id: string) {
  formError.value = ''
  hiding.value = [...hiding.value, id]
  const path = `/api/projects/${project.value}/blockers/${id}/clear`
  defer(String(t('blockers.cleared')), {
    restore: () => {
      hiding.value = hiding.value.filter((item) => item !== id)
    },
    commit: async (keepalive) => {
      if (keepalive) {
        await postKeepalive(path)
        return
      }
      try {
        await call(
          api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
            params: { path: { project: project.value, blockerId: id } },
          }),
        )
        await invalidateProject(project.value)
      } catch (err) {
        hiding.value = hiding.value.filter((item) => item !== id)
        formError.value = plainError((key, values) => String(t(key, values ?? {})), err)
      }
    },
  })
}

async function addDecision() {
  formError.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/decisions', {
        params: { path: { project: project.value } },
        body: {
          summary: decisionSummary.value,
          reason: decisionReason.value,
          ...(decisionImpact.value ? { impact: decisionImpact.value } : {}),
        },
      }),
    )
    decisionSummary.value = ''
    decisionReason.value = ''
    decisionImpact.value = ''
    deciding.value = false
    succeeded(String(t('blockers.added')))
    await invalidateProject(project.value)
  } catch (err) {
    formError.value = plainError((key, values) => String(t(key, values ?? {})), err)
  }
}
</script>

<template>
  <ListPage
    :title="t('blockers.title')"
    :total="view === 'blockers' ? blockers.data.value?.total : decisions.data.value?.total"
    :views="blockerViews"
    :view="view"
    @update:view="setQuery({ view: $event === 'decisions' ? 'decisions' : undefined })"
  >
    <template #filters>
      <FilterBar :clearable="q !== ''" @clear="setQuery({ q: undefined })">
        <SearchField
          :model-value="q"
          :label="searchLabel"
          @search="setQuery({ q: $event || undefined })"
        />
      </FilterBar>
    </template>
    <template #actions>
      <Button v-if="writable && view === 'blockers'" @click="reporting = true">{{
        t('blockers.report')
      }}</Button>
      <Button v-else-if="writable" @click="deciding = true">{{ t('blockers.add') }}</Button>
    </template>
    <p v-if="formError && !reporting && !deciding" role="alert">{{ formError }}</p>
    <AsyncState
      :pending="pending"
      :error="loadError"
      @retry="
        () => {
          void blockers.refetch()
          void decisions.refetch()
        }
      "
    >
      <div v-show="view === 'blockers'">
        <EmptyState v-if="blockerItems.length === 0">
          <p>
            {{
              q ? t('blockers.noMatch') : writable ? t('blockers.empty') : t('blockers.emptyQuiet')
            }}
          </p>
          <Button v-if="writable" @click="reporting = true">{{ t('blockers.report') }}</Button>
        </EmptyState>
        <ul v-else class="space-y-3">
          <li
            v-for="item in blockerItems"
            :key="item.id"
            class="rounded-lg border border-line bg-white p-3"
          >
            <p class="font-medium">{{ item.summary }}</p>
            <p class="text-sm text-muted">{{ item.waitingOn }} {{ item.requirements.join(' ') }}</p>
            <p v-if="item.dependencyName" class="text-sm" data-testid="blocker-dependency">
              {{ item.dependencyName }}
              {{ dependencyStatusLabel(item.dependencyStatus) }}
              {{ item.dependencyAgreedOn }}
              <span v-if="item.dependencyArrived">{{ t('blockers.arrived') }}</span>
            </p>
            <Button
              v-if="writable && item.status === 'open'"
              class="mt-2"
              variant="ghost"
              @click="clear(item.id)"
            >
              {{ t('blockers.clear') }}
            </Button>
          </li>
        </ul>
      </div>
      <div v-show="view === 'decisions'">
        <EmptyState v-if="(decisions.data.value?.items.length ?? 0) === 0">
          <p>
            {{
              q
                ? t('blockers.noMatch')
                : writable
                  ? t('blockers.emptyDecisions')
                  : t('blockers.emptyDecisionsQuiet')
            }}
          </p>
          <Button v-if="writable" @click="deciding = true">{{ t('blockers.add') }}</Button>
        </EmptyState>
        <ul v-else class="space-y-3">
          <li v-for="item in decisions.data.value?.items ?? []" :key="item.id">
            <p class="font-medium">{{ item.summary }}</p>
            <p class="text-sm">{{ item.reason }}</p>
          </li>
        </ul>
      </div>
    </AsyncState>
    <template v-if="view === 'decisions' && pager.visible" #pager>
      <ListPager
        :offset="offset"
        :total="decisions.data.value?.total"
        :page-size="pageSize"
        @update:offset="setOffset"
      />
    </template>
    <Sheet :open="reporting" :title="t('blockers.report')" @close="reporting = false">
      <form id="report-blocker" class="space-y-2" @submit.prevent="report">
        <p v-if="formError" role="alert">{{ formError }}</p>
        <Label for="blocker-summary">{{ t('blockers.summary') }}</Label>
        <Input id="blocker-summary" v-model="summary" name="summary" required />
        <Label for="blocker-waiting">{{ t('blockers.waiting') }}</Label>
        <Input id="blocker-waiting" v-model="waiting" name="waiting" />
        <Label for="blocker-requirements">{{ t('blockers.requirements') }}</Label>
        <Textarea id="blocker-requirements" v-model="requirements" name="requirements" rows="3" />
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="reporting = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="report-blocker">{{ t('blockers.report') }}</Button>
      </template>
    </Sheet>
    <Sheet :open="deciding" :title="t('blockers.add')" @close="deciding = false">
      <form id="add-decision" class="space-y-2" @submit.prevent="addDecision">
        <p v-if="formError" role="alert">{{ formError }}</p>
        <Label for="decision-summary">{{ t('blockers.summary') }}</Label>
        <Input id="decision-summary" v-model="decisionSummary" name="decision-summary" required />
        <Label for="decision-reason">{{ t('blockers.reason') }}</Label>
        <Input id="decision-reason" v-model="decisionReason" name="decision-reason" required />
        <Label for="decision-impact">{{ t('blockers.impact') }}</Label>
        <Input id="decision-impact" v-model="decisionImpact" name="decision-impact" />
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="deciding = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="add-decision">{{ t('blockers.add') }}</Button>
      </template>
    </Sheet>
  </ListPage>
</template>
