<script setup lang="ts">
import { vTabRail } from '@/lib/motion'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import type { components } from '@/api/schema'
import { ApiError, api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import WorkbenchPage from '@/components/templates/WorkbenchPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showDate, showWhen } from '@/lib/date'
import { projectWritable } from '@/lib/phases'
import { plainError } from '@/lib/errors'
import { notify, succeeded } from '@/lib/toast'
import ReqTree from './ReqTree.vue'

type Doc = components['schemas']['MasterDocView']
type Actor = components['schemas']['MasterActor']
type Node = components['schemas']['ReqNode']

const docKinds = ['requirements', 'prototype', 'design', 'test_plan'] as const
const tabs = [...docKinds, 'testing'] as const

const route = useRoute()
const router = useRouter()
const { t, locale } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const baselineId = computed(() =>
  typeof route.query.baseline === 'string' ? route.query.baseline : '',
)
const tab = computed(() => {
  const value = typeof route.query.kind === 'string' ? route.query.kind : 'requirements'
  return (tabs as readonly string[]).includes(value) ? value : 'requirements'
})

const uploadOpen = ref(false)
const baselineOpen = ref(false)
const note = ref('')
const markdown = ref('')
const file = ref<File | null>(null)
const linked = ref<string[]>([])
const baselineName = ref('')
const formError = ref<unknown>(null)
const busy = ref(false)
const fileStart = ref('')
let uploadTicket = 0

const {
  data: page,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'master-docs', baselineId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/master-docs', {
        params: {
          path: { project: project.value },
          query: baselineId.value ? { baseline: baselineId.value } : {},
        },
      }),
    ),
})

const active = computed(() => page.value?.docs.find((item) => item.kind === tab.value))
const shown = computed((): Doc | null => {
  const kind = active.value
  if (!kind) return null
  const version = Number(route.query.version ?? 0)
  if (String(route.query.kind ?? '') === kind.kind && version > 0) {
    const found = kind.history.find((item) => item.version === version)
    if (found) return found
  }
  const current = kind.current as Doc | null
  if (!current || current.version < 1) return null
  return current
})
const currentDoc = computed((): Doc | null => {
  const current = active.value?.current as Doc | null
  if (!current || current.version < 1) return null
  return current
})
const canSubmit = computed(() => (page.value?.allowedActions ?? []).includes('submit'))
const canBaseline = computed(() => (page.value?.allowedActions ?? []).includes('baseline'))
const baselineTitle = computed(() => {
  const id = page.value?.baseline?.id ?? ''
  if (!id) return String(t('master-docs.current'))
  const item = page.value?.baselines.find((row) => row.id === id)
  if (!item) return String(t('master-docs.current'))
  return `${item.name} · ${showDate(item.at)}`
})
const hasBody = computed(() => markdown.value.trim() !== '')
const uploadReady = computed(() => {
  if (busy.value || note.value.trim() === '') return false
  if (file.value) return true
  return hasBody.value
})
const baselineDocs = computed(() => {
  const sep = locale.value === 'en' ? ', ' : '、'
  const text = docKinds
    .map((name) => {
      const current = page.value?.docs.find((item) => item.kind === name)?.current
      const version = current && current.version >= 1 ? `v${current.version}` : '—'
      return `${t(`master-docs.kind.${name}`)} ${version}`
    })
    .join(sep)
  return t('master-docs.baselineHint', { docs: text })
})
const baselineReady = computed(() => baselineName.value.trim() !== '' && !busy.value)

function codes(nodes: Node[], out: { code: string; name: string }[] = []) {
  for (const node of nodes ?? []) {
    out.push({ code: node.code, name: node.name })
    codes(node.children ?? [], out)
  }
  return out
}

const requirementChoices = computed(() => {
  const set = page.value?.requirements
  return [...codes(set?.version ?? []), ...codes(set?.pool ?? [])]
})

function setTab(kind: string) {
  const query: Record<string, string> = {}
  if (baselineId.value) query.baseline = baselineId.value
  if (kind !== 'requirements') query.kind = kind
  void router.replace({ query })
}

function setBaseline(id: string) {
  const query: Record<string, string> = {}
  if (id) query.baseline = id
  if (tab.value !== 'requirements') query.kind = tab.value
  void router.replace({ query })
}

function actorLabel(actor: Actor) {
  if (actor.kind === 'agent') {
    return t('master-docs.agent', { name: actor.name, owner: actor.ownerName ?? '' })
  }
  return actor.name
}

function sizeText(bytes?: number) {
  if (!bytes) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function onFile(event: Event) {
  const input = event.target as HTMLInputElement
  file.value = input.files?.[0] ?? null
}

function toggleLinked(code: string, checked: boolean) {
  linked.value = checked ? [...linked.value, code] : linked.value.filter((item) => item !== code)
}

function closeUpload() {
  uploadTicket += 1
  uploadOpen.value = false
}

async function openUpload() {
  formError.value = null
  note.value = ''
  markdown.value = ''
  file.value = null
  linked.value = []
  fileStart.value = ''
  const mine = ++uploadTicket
  uploadOpen.value = true
  const doc = currentDoc.value
  const kindName = tab.value
  if (!doc) return
  if (doc.format !== 'markdown') {
    fileStart.value = doc.fileName ?? ''
    return
  }
  try {
    const response = await fetch(
      `/api/projects/${project.value}/master-docs/${kindName}/versions/${doc.version}/file`,
      { credentials: 'same-origin' },
    )
    if (!response.ok || mine !== uploadTicket || !uploadOpen.value) return
    const type = response.headers.get('content-type') ?? ''
    if (!type.includes('text/markdown') && !type.includes('text/plain')) return
    const text = await response.text()
    if (mine !== uploadTicket || !uploadOpen.value) return
    markdown.value = text
  } catch {
    return
  }
}

function openCompare() {
  void router.push(`/projects/${project.value}/master-docs/compare`)
}

function openBaseline() {
  formError.value = null
  baselineName.value = ''
  baselineOpen.value = true
}

async function readError(response: Response) {
  const payload = (await response.json().catch(() => null)) as {
    error?: { code?: string; message?: string }
  } | null
  throw new ApiError(
    response.status,
    payload?.error?.code ?? 'UNKNOWN',
    payload?.error?.message ?? response.statusText,
  )
}

async function submitUpload() {
  if (!uploadReady.value || !docKinds.includes(tab.value as (typeof docKinds)[number])) return
  formError.value = null
  busy.value = true
  try {
    let version = ''
    if (file.value) {
      const body = new FormData()
      body.set('file', file.value)
      body.set('note', note.value.trim())
      body.set('requirements', linked.value.join(','))
      const response = await fetch(`/api/projects/${project.value}/master-docs/${tab.value}/file`, {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'X-Guanka-Upload': '1' },
        body,
      })
      if (!response.ok) await readError(response)
      const payload = (await response.json().catch(() => null)) as { version?: number } | null
      version = payload?.version ? String(payload.version) : ''
    } else {
      const doc = await call(
        api.POST('/api/projects/{project}/master-docs/{kind}', {
          params: { path: { project: project.value, kind: tab.value } },
          body: { note: note.value.trim(), body: markdown.value, requirements: linked.value },
        }),
      )
      version = doc.version ? String(doc.version) : ''
    }
    closeUpload()
    succeeded(version ? translate('master-docs.uploaded', { version }) : translate('done.uploaded'))
    await refetch()
  } catch (err) {
    formError.value = err
  } finally {
    busy.value = false
  }
}

async function createBaseline() {
  if (!baselineReady.value) return
  formError.value = null
  busy.value = true
  try {
    await call(
      api.POST('/api/projects/{project}/baselines', {
        params: { path: { project: project.value } },
        body: { name: baselineName.value.trim() },
      }),
    )
    baselineOpen.value = false
    baselineName.value = ''
    await refetch()
    notify(String(t('master-docs.baselined')), { stamp: true })
  } catch (err) {
    formError.value = err
  } finally {
    busy.value = false
  }
}

function viewQuery(item: Doc) {
  const query: Record<string, string> = { kind: item.kind, version: String(item.version) }
  if (baselineId.value) query.baseline = baselineId.value
  return { path: `/projects/${project.value}/master-docs`, query }
}

function compareQuery(item: Doc) {
  return {
    path: `/projects/${project.value}/master-docs/compare`,
    query: {
      kind: item.kind,
      leftVersion: String(item.version),
      rightVersion: String(currentDoc.value?.version ?? ''),
    },
  }
}
</script>

<template>
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <WorkbenchPage v-if="page" :title="t('master-docs.title')">
      <template #actions>
        <Select
          id="baseline-select"
          data-testid="baseline-select"
          :aria-label="t('master-docs.view')"
          class="!w-auto min-w-32 max-w-96"
          :title="baselineTitle"
          :model-value="page.baseline?.id ?? ''"
          @update:model-value="setBaseline"
        >
          <option value="">{{ t('master-docs.current') }}</option>
          <option v-for="item in page.baselines" :key="item.id" :value="item.id">
            {{ item.name }} · {{ showDate(item.at) }}
          </option>
        </Select>
        <Button type="button" variant="ghost" @click="openCompare">
          {{ t('master-docs.compare') }}
        </Button>
        <Button v-if="canBaseline" type="button" data-testid="baseline-open" @click="openBaseline">
          {{ t('master-docs.baseline') }}
        </Button>
      </template>
      <template #tabs>
        <div
          v-tab-rail="tab"
          class="tab-strip flex flex-wrap gap-4 border-b border-line"
          role="tablist"
        >
          <button
            v-for="item in tabs"
            :key="item"
            type="button"
            role="tab"
            class="border-b-2 px-1 pb-2 text-sm"
            :class="
              tab === item
                ? 'border-primary font-medium text-primary'
                : 'border-transparent text-muted'
            "
            :aria-selected="tab === item"
            @click="setTab(item)"
          >
            {{ t(`master-docs.tab.${item}`) }}
          </button>
        </div>
      </template>
      <p
        v-if="page.baseline"
        data-testid="baseline-banner"
        class="mb-4 rounded-lg border border-line bg-white px-3 py-2 text-sm"
      >
        {{ t('master-docs.viewing', { name: page.baseline.name }) }}
        <button type="button" class="ml-3 text-primary" @click="setBaseline('')">
          {{ t('master-docs.back') }}
        </button>
      </p>
      <div v-if="tab === 'testing'" class="rounded-lg border border-line bg-white p-5">
        <p v-if="(page.testing ?? []).length === 0" class="text-sm text-muted">
          {{ t('master-docs.testingEmpty') }}
        </p>
        <table v-else class="w-full text-sm">
          <thead>
            <tr class="border-b text-left text-muted">
              <th class="p-2">{{ t('master-docs.tab.requirements') }}</th>
              <th class="p-2">{{ t('master-docs.cases') }}</th>
              <th class="p-2">{{ t('master-docs.run') }}</th>
              <th class="p-2">{{ t('master-docs.passed') }}</th>
              <th class="p-2">{{ t('master-docs.failed') }}</th>
              <th class="p-2">{{ t('master-docs.passRate') }}</th>
              <th class="p-2">{{ t('master-docs.openBugs') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="fact in page.testing" :key="fact.code" class="border-b">
              <td class="p-2">{{ fact.code }} {{ fact.name }}</td>
              <td class="p-2">{{ fact.cases }}</td>
              <td class="p-2">
                <RouterLink
                  v-if="fact.run"
                  class="underline"
                  :to="`/projects/${project}/test-runs/${fact.run}`"
                >
                  {{ fact.run }}
                </RouterLink>
                <span v-else>{{ t('master-docs.noRun') }}</span>
              </td>
              <td class="p-2">{{ fact.passed }}</td>
              <td class="p-2">{{ fact.failed }}</td>
              <td class="p-2">
                {{
                  fact.passed + fact.failed === 0 ? t('master-docs.noRate') : `${fact.passRate}%`
                }}
              </td>
              <td class="p-2">{{ fact.openBugs }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <template v-else>
        <article
          v-if="shown"
          data-testid="doc-preview"
          class="rounded-lg border border-line bg-white p-5"
        >
          <p class="text-sm text-muted">
            {{ t('master-docs.version', { version: shown.version }) }}
            · {{ actorLabel(shown.submitter) }} ·
            {{ showWhen(shown.createdAt, new Date(), t('time.yesterday')) }}
          </p>
          <p class="mt-1 text-sm">{{ shown.note }}</p>
          <!-- Server-sanitized Markdown. Prototype HTML is never placed here. -->
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-if="shown.html" class="md-body mt-4 text-sm" v-html="shown.html" />
          <img
            v-else-if="shown.format === 'image' && shown.downloadUrl"
            class="mt-4 max-w-full"
            :alt="shown.fileName || shown.note"
            :src="shown.downloadUrl"
          />
          <iframe
            v-else-if="shown.format === 'pdf' && shown.downloadUrl"
            class="mt-4 h-96 w-full rounded-lg border border-line"
            :title="t('master-docs.preview')"
            :src="shown.downloadUrl"
          />
          <template v-else-if="tab === 'prototype' && shown.previewUrl">
            <p class="mt-4 flex gap-3 text-sm">
              <a
                data-testid="prototype-open"
                class="text-primary"
                :href="shown.previewUrl"
                target="_blank"
                rel="noopener noreferrer"
                >{{ t('master-docs.openWindow') }}</a
              >
              <a
                v-if="shown.downloadUrl"
                data-testid="prototype-download"
                class="text-primary"
                :href="shown.downloadUrl"
                >{{ t('master-docs.download') }}</a
              >
            </p>
            <iframe
              class="mt-2 h-[70vh] min-h-[480px] w-full rounded-lg border border-line"
              sandbox="allow-scripts"
              referrerpolicy="no-referrer"
              :title="t('master-docs.preview')"
              :src="shown.previewUrl"
            />
          </template>
          <iframe
            v-else-if="shown.previewUrl"
            class="mt-4 h-96 w-full rounded-lg border border-line"
            sandbox="allow-scripts"
            referrerpolicy="no-referrer"
            :title="t('master-docs.preview')"
            :src="shown.previewUrl"
          />
          <p v-else-if="tab === 'prototype'" class="mt-4 text-sm">
            {{ t('master-docs.downloadOnly') }}
            <a v-if="shown.downloadUrl" class="ml-2 text-primary" :href="shown.downloadUrl">
              {{ shown.fileName || t('master-docs.download') }}
            </a>
          </p>
          <p v-else class="mt-4 text-sm">
            {{ shown.fileName }}
            <span v-if="shown.fileSize" class="text-muted"> {{ sizeText(shown.fileSize) }}</span>
            <a v-if="shown.downloadUrl" class="ml-2 text-primary" :href="shown.downloadUrl">
              {{ t('master-docs.download') }}
            </a>
          </p>
        </article>
        <p v-else class="rounded-lg border border-line bg-white p-5 text-sm text-muted">
          {{
            projectWritable(projectInfo?.status)
              ? t('master-docs.empty', { kind: t(`master-docs.kind.${tab}`) })
              : t('master-docs.emptyQuiet', { kind: t(`master-docs.kind.${tab}`) })
          }}
        </p>
        <section
          v-if="tab === 'requirements'"
          class="mt-4 rounded-lg border border-line bg-white p-5"
        >
          <h2 class="text-base font-semibold">{{ t('master-docs.versionSet') }}</h2>
          <p
            v-if="
              (page.requirements.version ?? []).length === 0 &&
              (page.requirements.pool ?? []).length === 0 &&
              (page.requirements.delivered ?? []).length === 0
            "
            class="mt-2 text-sm text-muted"
          >
            {{ t('master-docs.requirementsEmpty') }}
          </p>
          <ReqTree
            v-if="(page.requirements.version ?? []).length"
            :nodes="page.requirements.version"
          />
          <template v-if="(page.requirements.pool ?? []).length">
            <h2 class="mt-4 text-base font-semibold">{{ t('master-docs.pool') }}</h2>
            <ReqTree :nodes="page.requirements.pool" />
          </template>
          <template v-if="(page.requirements.delivered ?? []).length">
            <h2 class="mt-4 text-base font-semibold" data-testid="delivered">
              {{ t('master-docs.delivered') }}
            </h2>
            <ul class="mt-2 space-y-1 text-sm">
              <li v-for="item in page.requirements.delivered" :key="`${item.version}-${item.code}`">
                {{ item.code }}
                <span class="cell-clip" :title="item.name">{{ item.name }}</span>
                · {{ item.version }}
              </li>
            </ul>
          </template>
        </section>
      </template>
      <template #aside>
        <section
          v-if="tab === 'testing'"
          class="rounded-lg border border-line bg-white p-4 text-sm text-muted"
        >
          {{ t('master-docs.testingNote') }}
        </section>
        <section v-else class="rounded-lg border border-line bg-white p-4" data-testid="history">
          <h2 class="text-base font-semibold">{{ t('master-docs.history') }}</h2>
          <ul class="mt-3 space-y-3 text-sm">
            <li v-for="item in active?.history ?? []" :key="item.version">
              <p>
                {{ t('master-docs.version', { version: item.version }) }}
                {{ showWhen(item.createdAt, new Date(), t('time.yesterday')) }}
                {{ actorLabel(item.submitter) }}
              </p>
              <p class="text-muted">{{ item.note }}</p>
              <p v-if="item.requirements.length" class="text-muted">
                {{ item.requirements.join(' ') }}
              </p>
              <p class="mt-1 flex gap-3">
                <RouterLink class="text-primary" :to="viewQuery(item)">{{
                  t('master-docs.view')
                }}</RouterLink>
                <RouterLink
                  v-if="currentDoc && item.version !== currentDoc.version && item.version >= 1"
                  class="text-primary"
                  :to="compareQuery(item)"
                >
                  {{ t('master-docs.compareCurrent') }}
                </RouterLink>
              </p>
            </li>
          </ul>
          <Button
            v-if="canSubmit"
            class="mt-4"
            type="button"
            data-testid="upload-open"
            @click="openUpload"
          >
            {{ t('master-docs.upload') }}
          </Button>
        </section>
      </template>
    </WorkbenchPage>
  </AsyncState>
  <Sheet :open="uploadOpen" :title="t('master-docs.upload')" @close="closeUpload">
    <form
      id="upload-master"
      data-testid="upload-form"
      class="grid gap-3"
      @submit.prevent="submitUpload"
    >
      <Alert v-if="formError">{{ plainError(translate, formError) }}</Alert>
      <Label for="master-note">{{ t('master-docs.note') }}</Label>
      <Input id="master-note" v-model="note" />
      <p v-if="fileStart" class="text-sm text-muted" data-testid="file-start">
        {{ t('master-docs.fileStart', { name: fileStart }) }}
      </p>
      <Label for="master-body">{{ t('master-docs.markdown') }}</Label>
      <Textarea id="master-body" v-model="markdown" rows="8" />
      <Label for="master-file">{{ t('master-docs.file') }}</Label>
      <input
        id="master-file"
        class="text-sm"
        type="file"
        data-testid="master-file"
        @change="onFile"
      />
      <fieldset>
        <legend class="text-sm font-medium">{{ t('master-docs.linked') }}</legend>
        <label
          v-for="item in requirementChoices"
          :key="item.code"
          class="mt-1 flex items-center gap-2 text-sm"
        >
          <input
            class="accent-primary"
            type="checkbox"
            :checked="linked.includes(item.code)"
            @change="toggleLinked(item.code, ($event.target as HTMLInputElement).checked)"
          />
          {{ item.code }} {{ item.name }}
        </label>
      </fieldset>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="closeUpload">{{ t('actions.cancel') }}</Button>
      <Button
        type="submit"
        form="upload-master"
        data-testid="upload-submit"
        :disabled="!uploadReady"
      >
        {{ t('master-docs.upload') }}
      </Button>
    </template>
  </Sheet>
  <Dialog :open="baselineOpen" :title="t('master-docs.baseline')" @close="baselineOpen = false">
    <form id="create-baseline" class="grid gap-3" @submit.prevent="createBaseline">
      <Alert v-if="formError">{{ plainError(translate, formError) }}</Alert>
      <Label for="baseline-name">{{ t('master-docs.baselineName') }}</Label>
      <Input id="baseline-name" v-model="baselineName" data-testid="baseline-name" />
      <p class="text-sm text-muted" data-testid="baseline-hint">{{ baselineDocs }}</p>
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="baselineOpen = false">{{
        t('actions.cancel')
      }}</Button>
      <Button
        type="submit"
        form="create-baseline"
        data-testid="baseline-submit"
        :disabled="!baselineReady"
        :pending="busy"
      >
        {{ t('master-docs.baseline') }}
      </Button>
    </template>
  </Dialog>
</template>
