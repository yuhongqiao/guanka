<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { ApiError, api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import ListPage from '@/components/templates/ListPage.vue'
import ArtifactLink from '@/components/ArtifactLink.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { baselineDocsLine } from '@/lib/baseline'
import { showDate } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { PHASES, projectWritable } from '@/lib/phases'
import type { components } from '@/api/schema'

type Delivery = components['schemas']['Delivery']
type DeliveryItem = components['schemas']['DeliveryItem']

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project ?? ''))
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const explicit = computed(() => {
  const value = route.params.version
  return typeof value === 'string' && value !== ''
})
const error = ref<unknown>(null)

const versions = useQuery({
  queryKey: computed(() => ['projects', project.value, 'versions', 'delivery-pick']),
  enabled: computed(() => !explicit.value),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions', { params: { path: { project: project.value } } }),
    ),
})

const chosen = computed(() => {
  if (explicit.value) return String(route.params.version)
  const items = versions.data.value?.items ?? []
  return items.find((item) => item.status === 'open')?.code ?? items[0]?.code ?? ''
})

const delivery = useQuery({
  queryKey: computed(() => ['projects', project.value, 'delivery', chosen.value]),
  enabled: computed(() => chosen.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/versions/{version}/delivery', {
        params: { path: { project: project.value, version: chosen.value } },
      }),
    ),
})

const pending = computed(() => {
  if (explicit.value) return delivery.isLoading.value
  if (versions.isLoading.value) return true
  if (chosen.value === '') return false
  return delivery.isLoading.value
})
const loadError = computed(() =>
  explicit.value ? delivery.error.value : (versions.error.value ?? delivery.error.value),
)
const noVersion = computed(
  () =>
    !explicit.value && !versions.isLoading.value && !versions.error.value && chosen.value === '',
)
const list = computed(() => delivery.data.value)
const baselineText = computed(() =>
  baselineDocsLine(list.value?.baseline?.docs, (kind) => translate(`master-docs.kind.${kind}`)),
)

function boundaryText(bound: DeliveryItem['boundaries'][number]) {
  if (bound.kind === 'dependency' && bound.name) {
    const statusKey = `dependencies.statusValue.${bound.status ?? ''}`
    const status = bound.status ? translate(statusKey) : ''
    let line = translate('delivery.depLine', {
      name: bound.name,
      party: bound.party ?? '',
      status,
    })
    if (bound.needed) {
      line +=
        translate('delivery.needsStop') + translate('delivery.needs', { needed: bound.needed })
    }
    return line
  }
  if (bound.kind === 'blocker' && bound.summary) {
    if (bound.waitingOn) {
      return translate('delivery.blockerLine', {
        summary: bound.summary,
        waiting: bound.waitingOn,
      })
    }
    return bound.summary
  }
  if (bound.kind === 'skipped' && bound.phase) {
    const phase = translate(`phase.${bound.phase}`)
    if (bound.note) return translate('delivery.skippedLine', { phase, note: bound.note })
    return phase
  }
  return bound.text
}

function phasePlan(row: Delivery, phase: string) {
  return row.phases.find((item) => item.phase === phase)
}

function phaseStatus(item: DeliveryItem, phase: string) {
  return item.phases.find((row) => row.phase === phase)?.status ?? 'not_started'
}

function phasePassedOn(item: DeliveryItem, phase: string) {
  return item.phases.find((row) => row.phase === phase)?.passedOn ?? ''
}

function rate(item: DeliveryItem) {
  return item.passed + item.failed > 0 ? `${item.passRate}%` : translate('delivery.noRate')
}

function classLabel(value: string) {
  if (value === 'released') return translate('delivery.released')
  if (value === 'skipped') return translate('delivery.skipped')
  return translate('delivery.doing')
}

async function readFile(path: string) {
  const response = await fetch(path, { credentials: 'same-origin' })
  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as {
      error?: { code?: string; message?: string }
    } | null
    throw new ApiError(
      response.status,
      payload?.error?.code ?? 'UNKNOWN',
      payload?.error?.message ?? response.statusText,
    )
  }
  return response.blob()
}

async function printList() {
  if (!list.value) return
  error.value = null
  try {
    const blob = await readFile(
      `/api/projects/${project.value}/versions/${list.value.version}/delivery?format=html`,
    )
    window.open(URL.createObjectURL(blob), '_blank', 'noopener')
  } catch (err) {
    error.value = err
  }
}

async function downloadCsv() {
  if (!list.value) return
  error.value = null
  try {
    const blob = await readFile(
      `/api/projects/${project.value}/versions/${list.value.version}/delivery?format=csv`,
    )
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = `${list.value.version}-delivery.csv`
    document.body.appendChild(link)
    link.click()
    link.remove()
  } catch (err) {
    error.value = err
  }
}

function retry() {
  if (!explicit.value) void versions.refetch()
  if (chosen.value !== '') void delivery.refetch()
}
</script>

<template>
  <ListPage :title="list ? `${t('delivery.title')} · ${list.version}` : t('delivery.title')">
    <template v-if="list" #actions>
      <Button data-testid="delivery-print" @click="printList">{{ t('delivery.print') }}</Button>
      <Button variant="ghost" data-testid="delivery-csv" @click="downloadCsv">{{
        t('delivery.csv')
      }}</Button>
    </template>
    <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
    <AsyncState :pending="pending" :error="loadError" :empty="false" @retry="retry">
      <p v-if="noVersion" data-testid="delivery-empty" class="text-sm text-muted">
        {{
          projectWritable(projectInfo?.status)
            ? t('delivery.needVersion')
            : t('delivery.needVersionQuiet')
        }}
      </p>
      <div v-else-if="list" class="space-y-4">
        <p v-if="list.scope" class="text-sm">
          <span class="text-muted">{{ t('delivery.scope') }}</span> {{ list.scope }}
        </p>
        <p v-if="list.baseline" data-testid="delivery-baseline" class="text-sm">
          {{
            t('delivery.deliveryBaseline', {
              name: list.baseline.name,
              date: showDate(list.baseline.at),
            })
          }}
          · {{ baselineText }}
        </p>
        <p v-else data-testid="delivery-baseline" class="text-sm text-muted">
          {{ t('delivery.needBaseline') }} · {{ baselineText }}
        </p>
        <div class="flex flex-wrap gap-6">
          <p>
            <span class="metric-value">{{ list.released }}</span>
            <span class="text-xs text-muted">{{ t('delivery.released') }}</span>
          </p>
          <p>
            <span class="metric-value">{{ list.inProgress }}</span>
            <span class="text-xs text-muted">{{ t('delivery.doing') }}</span>
          </p>
          <p>
            <span class="metric-value">{{ list.skipped }}</span>
            <span class="text-xs text-muted">{{ t('delivery.skipped') }}</span>
          </p>
        </div>
        <section>
          <h2 class="text-base font-semibold">{{ t('delivery.plan') }}</h2>
          <ul class="mt-2 text-sm text-muted">
            <li v-for="phase in PHASES" :key="phase">
              {{
                t('delivery.planLine', {
                  phase: t(`phase.${phase}`),
                  planned: phasePlan(list, phase)?.plannedOn || '—',
                  actual: phasePlan(list, phase)?.passedOn || '—',
                })
              }}<template v-if="phasePlan(list, phase)?.adjusted">{{
                t('delivery.planBaseline', {
                  date: phasePlan(list, phase)?.baselineOn || '—',
                })
              }}</template>
            </li>
          </ul>
        </section>
        <div class="overflow-x-auto rounded-lg border border-line bg-white">
          <table class="delivery-table list-table w-full text-sm">
            <thead>
              <tr class="border-b border-line text-left text-muted">
                <th data-primary class="req p-3 font-medium">{{ t('delivery.requirement') }}</th>
                <th class="phase p-3 font-medium">{{ t('delivery.phases') }}</th>
                <th class="build fit p-3 font-medium">{{ t('delivery.build') }}</th>
                <th class="fit p-3 font-medium">{{ t('delivery.verify') }}</th>
                <th class="deploy p-3 font-medium">{{ t('delivery.deploy') }}</th>
                <th class="bound p-3 font-medium">{{ t('delivery.boundary') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="item in list.items"
                :key="item.code"
                class="border-b border-line align-top"
              >
                <td class="req p-3">
                  <RouterLink
                    class="block text-primary"
                    :title="`${item.code} ${item.name}`"
                    :to="`/projects/${project}/requirements/${item.code}`"
                  >
                    <span class="cell-fit block">{{ item.code }}</span>
                    <span class="req-name">{{ item.name }}</span>
                  </RouterLink>
                  <p v-if="item.appended" class="text-xs" :title="item.appendReason">
                    {{ t('scope.appended')
                    }}<template v-if="item.appendReason"> · {{ item.appendReason }}</template>
                  </p>
                  <p class="cell-fit text-xs text-muted">{{ classLabel(item.class) }}</p>
                </td>
                <td class="phase p-3">
                  <p v-for="phase in PHASES" :key="phase">
                    <span class="status" :data-status="phaseStatus(item, phase)">
                      <StatusIcon :status="phaseStatus(item, phase)" />
                      <span class="cell-fit">{{ t(`phase.${phase}`) }}</span>
                      <span class="cell-fit">{{ t(`status.${phaseStatus(item, phase)}`) }}</span>
                      <span v-if="phasePassedOn(item, phase)" class="cell-fit">{{
                        phasePassedOn(item, phase)
                      }}</span>
                    </span>
                  </p>
                </td>
                <td class="build p-3">
                  <p v-if="item.backfill">{{ item.backfill }}</p>
                  <p v-else class="cell-fit">
                    {{ t('delivery.doneTasks', { count: item.doneTasks }) }}
                  </p>
                  <p
                    v-for="(line, index) in item.evidence"
                    :key="index"
                    class="whitespace-pre-wrap"
                  >
                    {{ line }}
                  </p>
                  <p v-for="link in item.links" :key="link">
                    <ArtifactLink class="text-primary" :href="link" />
                  </p>
                </td>
                <td class="fit p-3">
                  <p class="whitespace-nowrap">
                    {{ t('delivery.cases', { count: item.caseCount }) }}
                  </p>
                  <p class="whitespace-nowrap">{{ rate(item) }}</p>
                  <p class="whitespace-nowrap">
                    {{ t('delivery.bugs', { count: item.openBugs }) }}
                  </p>
                </td>
                <td class="deploy p-3">
                  <p v-if="item.deployments.length === 0">{{ t('states.none') }}</p>
                  <p v-for="deploy in item.deployments" :key="`${deploy.environment}-${deploy.at}`">
                    <span class="whitespace-nowrap">{{ deploy.environment }}</span>
                    <span class="whitespace-nowrap text-muted">{{ deploy.at }}</span>
                  </p>
                </td>
                <td class="bound p-3">
                  <p v-if="item.boundaries.length === 0">{{ t('states.none') }}</p>
                  <p v-for="(bound, index) in item.boundaries" :key="index">
                    {{ boundaryText(bound) }}
                    <span v-if="bound.deadline" class="whitespace-nowrap">{{
                      bound.deadline
                    }}</span>
                  </p>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <section v-if="(list.removed ?? []).length > 0" data-testid="delivery-removed">
          <h2 class="text-base font-semibold">{{ t('delivery.removed') }}</h2>
          <ul class="mt-2 text-sm">
            <li v-for="item in list.removed" :key="item.code">
              {{ item.code }} {{ item.name }}
              {{ t('delivery.movedTo', { target: item.to || t('requirements.pool') }) }}
              {{ item.reason }} {{ showDate(item.at) }}
            </li>
          </ul>
        </section>
        <section
          v-if="
            (list.leftovers?.bugs?.length ?? 0) +
              (list.leftovers?.dependencies?.length ?? 0) +
              (list.leftovers?.removed?.length ?? 0) +
              (list.leftovers?.openRequirements?.length ?? 0) >
            0
          "
          data-testid="delivery-leftovers"
        >
          <h2 class="text-base font-semibold">{{ t('delivery.leftovers') }}</h2>
          <div class="mt-2 space-y-2 text-sm">
            <div v-if="(list.leftovers?.bugs?.length ?? 0) > 0">
              <p class="text-muted">{{ t('delivery.bug') }}</p>
              <p v-for="item in list.leftovers?.bugs ?? []" :key="item.code || item.name">
                {{ item.code }} {{ item.name }}
              </p>
            </div>
            <div v-if="(list.leftovers?.dependencies?.length ?? 0) > 0">
              <p class="text-muted">{{ t('delivery.dependency') }}</p>
              <p v-for="item in list.leftovers?.dependencies ?? []" :key="item.name">
                {{ item.name }}
              </p>
            </div>
            <div v-if="(list.leftovers?.removed?.length ?? 0) > 0">
              <p class="text-muted">{{ t('delivery.removedReq') }}</p>
              <p v-for="item in list.leftovers?.removed ?? []" :key="item.code">
                {{ item.code }} {{ item.name }}
              </p>
            </div>
            <div v-if="(list.leftovers?.openRequirements?.length ?? 0) > 0">
              <p class="text-muted">{{ t('delivery.openReq') }}</p>
              <p v-for="item in list.leftovers?.openRequirements ?? []" :key="item.code">
                {{ item.code }} {{ item.name }}
                {{
                  t('delivery.phaseStatus', {
                    phase: t(`phase.${item.phase}`),
                    status: t(`status.${item.status}`),
                  })
                }}
              </p>
            </div>
          </div>
        </section>
      </div>
    </AsyncState>
  </ListPage>
</template>
