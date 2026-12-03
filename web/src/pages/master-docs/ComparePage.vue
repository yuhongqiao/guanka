<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import { showDate } from '@/lib/date'

type Doc = components['schemas']['MasterDocView']

const kinds = ['requirements', 'prototype', 'design', 'test_plan'] as const

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const left = computed(() => (typeof route.query.left === 'string' ? route.query.left : ''))
const right = computed(() => (typeof route.query.right === 'string' ? route.query.right : ''))
const kind = computed(() => (typeof route.query.kind === 'string' ? route.query.kind : ''))
const leftVersion = computed(() => Number(route.query.leftVersion ?? 0))
const rightVersion = computed(() => Number(route.query.rightVersion ?? 0))
const versionReady = computed(
  () =>
    kinds.includes(kind.value as (typeof kinds)[number]) &&
    leftVersion.value >= 1 &&
    rightVersion.value >= 1,
)
const baselineReady = computed(() => left.value !== '' && right.value !== '')
const ready = computed(() => versionReady.value || baselineReady.value)

const pickLeft = ref(left.value || 'current')
const pickRight = ref(right.value || 'current')
const pickKind = ref(kind.value || 'requirements')
const pickFrom = ref(leftVersion.value >= 1 ? String(leftVersion.value) : '1')
const pickTo = ref(rightVersion.value >= 1 ? String(rightVersion.value) : '2')
const versionsReady = computed(() => Number(pickFrom.value) >= 1 && Number(pickTo.value) >= 1)

const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'master-docs', 'compare-pick']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/master-docs', {
        params: { path: { project: project.value } },
      }),
    ),
})

const {
  data: compared,
  isPending: comparePending,
  error: compareError,
  refetch: refetchCompare,
} = useQuery({
  queryKey: computed(() => [
    'projects',
    project.value,
    'master-docs',
    'compare',
    left.value,
    right.value,
    kind.value,
    leftVersion.value,
    rightVersion.value,
  ]),
  enabled: ready,
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/master-docs/compare', {
        params: {
          path: { project: project.value },
          query: versionReady.value
            ? { kind: kind.value, leftVersion: leftVersion.value, rightVersion: rightVersion.value }
            : { left: left.value, right: right.value },
        },
      }),
    ),
})

function sideLabel(value: string) {
  return value === 'current' ? String(t('master-docs.current')) : value
}

function goBaselines() {
  void router.push({
    path: `/projects/${project.value}/master-docs/compare`,
    query: { left: pickLeft.value, right: pickRight.value },
  })
}

function goVersions() {
  if (!versionsReady.value) return
  void router.push({
    path: `/projects/${project.value}/master-docs/compare`,
    query: {
      kind: pickKind.value,
      leftVersion: String(Number(pickFrom.value)),
      rightVersion: String(Number(pickTo.value)),
    },
  })
}

function markdownSide(doc: Doc | null | undefined) {
  return doc?.format === 'markdown'
}
</script>

<template>
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <WorkbenchPage v-if="page" :title="t('master-docs.compareTitle')">
      <AsyncState
        v-if="ready"
        :pending="comparePending"
        :error="compareError"
        @retry="refetchCompare()"
      >
        <div v-if="compared" class="space-y-4">
          <p class="text-sm text-muted">
            {{ sideLabel(compared.leftLabel) }}
            →
            {{ sideLabel(compared.rightLabel) }}
          </p>
          <article
            v-for="doc in compared.docs"
            :key="doc.kind"
            class="rounded-lg border border-line bg-white p-4"
          >
            <h2 class="text-base font-semibold">{{ t(`master-docs.kind.${doc.kind}`) }}</h2>
            <p
              v-if="!doc.left && !doc.right"
              class="mt-2 text-sm text-muted"
              data-testid="compare-neither"
            >
              {{ t('master-docs.neither') }}
            </p>
            <div
              v-else-if="markdownSide(doc.left) || markdownSide(doc.right)"
              data-testid="compare-lines"
            >
              <p v-if="(doc.lines ?? []).length === 0" class="mt-2 text-sm text-muted">
                {{ t('master-docs.noDiff') }}
              </p>
              <pre v-else class="mt-2 overflow-auto font-mono text-sm whitespace-pre-wrap">
                <div
                  v-for="(line, index) in doc.lines"
                  :key="index"
                  :class="line.op === 'add' ? 'text-success' : line.op === 'del' ? 'text-danger' : ''"
                >{{ line.op === 'add' ? '+' : line.op === 'del' ? '−' : ' ' }} {{ line.text }}</div>
              </pre>
            </div>
            <div v-else class="mt-3 grid gap-3 sm:grid-cols-2">
              <section v-for="side in [doc.left, doc.right]" :key="side?.version" class="text-sm">
                <p v-if="side">
                  {{ t('master-docs.version', { version: side.version }) }}
                  {{ side.fileName }}
                </p>
                <img
                  v-if="side?.format === 'image' && side.downloadUrl"
                  class="mt-2 max-w-full"
                  :alt="side.fileName || ''"
                  :src="side.downloadUrl"
                />
                <iframe
                  v-else-if="side?.format === 'pdf' && side.downloadUrl"
                  class="mt-2 h-64 w-full rounded border border-line"
                  :title="side.fileName || t('master-docs.preview')"
                  :src="side.downloadUrl"
                />
                <iframe
                  v-else-if="side?.previewUrl"
                  class="mt-2 h-64 w-full rounded border border-line"
                  sandbox="allow-scripts"
                  referrerpolicy="no-referrer"
                  :title="t('master-docs.preview')"
                  :src="side.previewUrl"
                />
                <a
                  v-else-if="side?.downloadUrl"
                  class="mt-2 inline-block text-primary"
                  :href="side.downloadUrl"
                >
                  {{ t('master-docs.download') }}
                </a>
              </section>
            </div>
          </article>
          <section
            v-if="baselineReady"
            data-testid="req-changes"
            class="rounded-lg border border-line bg-white p-4"
          >
            <h2 class="text-base font-semibold">{{ t('master-docs.versionSet') }}</h2>
            <p v-if="(compared.requirements ?? []).length === 0" class="mt-2 text-sm text-muted">
              {{ t('master-docs.noReqChanges') }}
            </p>
            <ul v-else class="mt-2 space-y-1 text-sm">
              <li v-for="item in compared.requirements" :key="`${item.kind}-${item.code}`">
                {{ t(`master-docs.change.${item.kind}`, { code: item.code, name: item.name }) }}
              </li>
            </ul>
          </section>
        </div>
      </AsyncState>
      <p v-else class="text-sm text-muted">{{ t('master-docs.pick') }}</p>
      <template #aside>
        <form
          class="grid gap-3 rounded-lg border border-line bg-white p-4"
          @submit.prevent="goBaselines"
        >
          <h2 class="text-base font-semibold">{{ t('master-docs.pickBaselines') }}</h2>
          <Label for="compare-left">{{ t('master-docs.left') }}</Label>
          <Select id="compare-left" v-model="pickLeft">
            <option value="current">{{ t('master-docs.current') }}</option>
            <option v-for="item in page.baselines" :key="item.id" :value="item.id">
              {{ item.name }} · {{ showDate(item.at) }}
            </option>
          </Select>
          <Label for="compare-right">{{ t('master-docs.right') }}</Label>
          <Select id="compare-right" v-model="pickRight">
            <option value="current">{{ t('master-docs.current') }}</option>
            <option v-for="item in page.baselines" :key="`right-${item.id}`" :value="item.id">
              {{ item.name }} · {{ showDate(item.at) }}
            </option>
          </Select>
          <Button type="submit">{{ t('master-docs.compare') }}</Button>
        </form>
        <form
          class="grid gap-3 rounded-lg border border-line bg-white p-4"
          @submit.prevent="goVersions"
        >
          <h2 class="text-base font-semibold">{{ t('master-docs.pickVersions') }}</h2>
          <Label for="compare-kind">{{ t('master-docs.tab.design') }}</Label>
          <Select id="compare-kind" v-model="pickKind">
            <option v-for="item in kinds" :key="item" :value="item">
              {{ t(`master-docs.kind.${item}`) }}
            </option>
          </Select>
          <Label for="compare-from">{{ t('master-docs.fromVersion') }}</Label>
          <Input id="compare-from" v-model="pickFrom" type="number" min="1" />
          <Label for="compare-to">{{ t('master-docs.toVersion') }}</Label>
          <Input id="compare-to" v-model="pickTo" type="number" min="1" />
          <Button type="submit" :disabled="!versionsReady">{{ t('master-docs.compare') }}</Button>
        </form>
      </template>
    </WorkbenchPage>
  </AsyncState>
</template>
