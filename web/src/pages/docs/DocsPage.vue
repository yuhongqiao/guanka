<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import SearchField from '@/components/SearchField.vue'
import FilterBar from '@/components/templates/FilterBar.vue'
import ListPage from '@/components/templates/ListPage.vue'
import EmptyState from '@/components/EmptyState.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { showWhen } from '@/lib/date'
import { syncFailureText } from '@/lib/syncReason'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canEditDoc, projectWritable } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t, te } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const creating = ref(false)
const showPreview = ref(false)
const form = reactive({ path: '', title: '', body: '' })

const repoPath = computed(() => {
  const value = route.params.docPath
  if (Array.isArray(value)) return value.map((part) => decodeURIComponent(part)).join('/')
  return typeof value === 'string' ? value : ''
})

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const editor = computed(
  () => projectWritable(projectInfo.value?.status) && canEditDoc(projectInfo.value?.myRole),
)

const {
  data: docs,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'docs']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}/docs', { params: { path: { project: project.value } } })),
})
const {
  data: repoDocs,
  isPending: repoPending,
  error: repoError,
  refetch: refetchRepo,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'repo-docs']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/repo-docs', {
        params: { path: { project: project.value } },
      }),
    ),
})
const {
  data: file,
  isPending: filePending,
  error: fileError,
  refetch: refetchFile,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'repo-docs', 'file', repoPath.value]),
  enabled: computed(() => repoPath.value !== ''),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/repo-docs/file', {
        params: { path: { project: project.value }, query: { path: repoPath.value } },
      }),
    ),
})

watch(repoPath, () => {
  showPreview.value = false
})

function groupByDir<T extends { path: string }>(items: T[]) {
  const map = new Map<string, T[]>()
  for (const item of items) {
    const slash = item.path.lastIndexOf('/')
    const dir = slash === -1 ? '' : item.path.slice(0, slash)
    map.set(dir, [...(map.get(dir) ?? []), item])
  }
  return [...map.entries()].sort(([a], [b]) => a.localeCompare(b, 'zh'))
}

const needle = computed(() => queryText(route.query.q).trim().toLowerCase())
const groups = computed(() =>
  groupByDir((docs.value?.items ?? []).filter((item) => matchesDoc(item.title, item.path))),
)
const visibleCount = computed(() =>
  groups.value.reduce((count, [, items]) => count + items.length, 0),
)
const repoItems = computed(() =>
  (repoDocs.value?.items ?? []).filter((item) => matchesDoc(item.title || '', item.path)),
)
const repoGroups = computed(() => groupByDir(repoItems.value))
const looseIssues = computed(() => repoDocs.value?.issues ?? [])

function queryText(value: unknown) {
  return typeof value === 'string' ? value : ''
}

function setQuery(patch: Record<string, string | undefined>) {
  const next: Record<string, string> = {}
  for (const [key, value] of Object.entries(route.query)) {
    if (typeof value === 'string' && value !== '') next[key] = value
  }
  for (const [key, value] of Object.entries(patch)) {
    if (!value) delete next[key]
    else next[key] = value
  }
  void router.replace({ query: next })
}

function matchesDoc(title: string, path: string) {
  if (!needle.value) return true
  return `${title} ${path}`.toLowerCase().includes(needle.value)
}

function repoTo(path: string) {
  const encoded = path
    .split('/')
    .map((part) => encodeURIComponent(part))
    .join('/')
  return `/projects/${project.value}/repo-docs/${encoded}`
}

function ruleText(rule: string): string {
  const key = `docs.rules.${rule}`
  return te(key) ? translate(key) : translate('docs.rules.other')
}

function syncLine(): string {
  const page = repoDocs.value
  if (!page?.syncedAt) return translate('docs.neverSynced')
  const time = showWhen(page.syncedAt, new Date(), translate('time.yesterday'))
  const result = page.syncOk
    ? translate('docs.syncOk')
    : syncFailureText(page.syncReason, translate('docs.syncFailed'), translate, te)
  if (!page.syncOk) return translate('docs.syncedFailed', { time, result })
  return translate('docs.synced', { time, result, count: page.changed })
}

async function create() {
  error.value = null
  try {
    const doc = await call(
      api.POST('/api/projects/{project}/docs', {
        params: { path: { project: project.value } },
        body: { path: form.path, title: form.title, body: form.body },
      }),
    )
    form.path = ''
    form.title = ''
    form.body = ''
    creating.value = false
    succeeded(translate('docs.created'))
    await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'docs'] })
    await router.push(`/projects/${project.value}/docs/${doc.id}`)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('docs.title')" :total="needle && docs ? visibleCount : docs?.total">
    <template v-if="editor" #actions>
      <Button @click="creating = true">{{ t('docs.create') }}</Button>
    </template>
    <template #filters>
      <FilterBar>
        <SearchField
          :model-value="queryText(route.query.q)"
          :label="t('docs.search')"
          testid="doc-search"
          @search="setQuery({ q: $event || undefined })"
        />
      </FilterBar>
    </template>
    <Alert v-if="error && !creating">{{ plainError(translate, error) }}</Alert>
    <div class="grid gap-6 lg:grid-cols-[16rem_minmax(0,1fr)]">
      <div class="space-y-4">
        <section class="rounded-lg border border-line bg-white p-2">
          <h2 class="px-2 py-1 text-xs font-semibold text-muted">{{ t('docs.online') }}</h2>
          <AsyncState :pending="isPending" :error="loadError" @retry="refetch">
            <EmptyState v-if="groups.length === 0" class="m-2">
              <p>{{ needle ? t('docs.noMatch') : t('docs.empty') }}</p>
              <Button v-if="editor && !needle" @click="creating = true">{{
                t('docs.create')
              }}</Button>
            </EmptyState>
            <div v-for="[dir, items] in groups" :key="dir || 'root'" class="px-2 py-2">
              <h3 class="px-2 text-xs font-semibold text-muted">
                {{ dir || t('docs.root') }}
              </h3>
              <ul class="mt-1">
                <li v-for="doc in items" :key="doc.id">
                  <RouterLink
                    class="quiet-link flex items-baseline justify-between gap-3 rounded-lg px-2 py-2 no-underline hover:bg-canvas"
                    :to="`/projects/${project}/docs/${doc.id}`"
                  >
                    <span
                      class="cell-clip min-w-0 max-w-full font-medium text-ink"
                      :title="doc.title"
                      >{{ doc.title }}</span
                    >
                    <span class="min-w-0 truncate text-xs text-muted" :title="doc.path">{{
                      doc.path
                    }}</span>
                  </RouterLink>
                </li>
              </ul>
            </div>
          </AsyncState>
        </section>
        <section class="rounded-lg border border-line bg-white p-2">
          <h2 class="px-2 py-1 text-xs font-semibold text-muted">{{ t('docs.repo') }}</h2>
          <AsyncState :pending="repoPending" :error="repoError" @retry="refetchRepo">
            <p v-if="repoDocs?.bound" class="px-2 py-1 text-xs text-muted">{{ syncLine() }}</p>
            <EmptyState v-if="!repoDocs?.bound" class="m-2">
              <p>{{ t('docs.repoEmpty') }}</p>
            </EmptyState>
            <EmptyState v-else-if="repoItems.length === 0" class="m-2">
              <p>{{ needle ? t('docs.repoNoMatch') : t('docs.repoNone') }}</p>
            </EmptyState>
            <div v-for="[dir, items] in repoGroups" :key="dir || 'repo-root'" class="px-2 py-2">
              <h3 class="px-2 text-xs font-semibold text-muted">
                {{ dir || t('docs.root') }}
              </h3>
              <ul class="mt-1">
                <li v-for="item in items" :key="item.path">
                  <RouterLink
                    class="quiet-link block rounded-lg px-2 py-2 no-underline hover:bg-canvas"
                    :to="repoTo(item.path)"
                  >
                    <span
                      class="cell-clip min-w-0 max-w-full font-medium text-ink"
                      :title="item.title || item.path"
                      >{{ item.title || item.path }}</span
                    >
                    <span
                      v-for="issue in item.issues"
                      :key="issue.rule"
                      class="mt-1 block text-xs text-warning"
                    >
                      {{ ruleText(issue.rule) }}
                    </span>
                  </RouterLink>
                </li>
              </ul>
            </div>
            <ul v-if="looseIssues.length" class="m-2 space-y-1 text-xs text-warning">
              <li v-for="issue in looseIssues" :key="`${issue.path}-${issue.rule}`">
                {{ issue.path }} · {{ ruleText(issue.rule) }}
              </li>
            </ul>
          </AsyncState>
        </section>
      </div>
      <section class="min-w-0">
        <p v-if="!repoPath" class="text-sm text-muted">{{ t('docs.pick') }}</p>
        <AsyncState v-else :pending="filePending" :error="fileError" @retry="refetchFile">
          <article v-if="file" class="rounded-lg border border-line bg-white p-5">
            <h2 class="text-base font-semibold">{{ file.title || file.path }}</h2>
            <p class="mt-1 text-xs text-muted">{{ file.path }}</p>
            <ul v-if="file.issues.length" class="mt-3 space-y-1 text-sm text-warning">
              <li v-for="issue in file.issues" :key="issue.rule">{{ ruleText(issue.rule) }}</li>
            </ul>
            <p v-if="file.requirements.length" class="mt-3 text-sm">
              {{ t('docs.requirements') }}
              <RouterLink
                v-for="item in file.requirements"
                :key="item.code"
                class="ml-2"
                :to="`/projects/${project}/requirements/${item.code}`"
              >
                {{ item.code }}
              </RouterLink>
            </p>
            <!-- Server-sanitized Markdown. Prototype source is never put here. -->
            <!-- eslint-disable-next-line vue/no-v-html -->
            <div v-if="file.html" class="md-body mt-4" v-html="file.html" />
            <img
              v-else-if="file.kind === 'image'"
              class="mt-4 max-w-full"
              :alt="file.title || file.path"
              :src="file.downloadUrl"
            />
            <div v-else-if="file.kind === 'prototype'" class="mt-4">
              <Button v-if="file.previewUrl" type="button" @click="showPreview = true">
                {{ t('docs.openSandbox') }}
              </Button>
              <a v-else class="text-sm" :href="file.downloadUrl">{{ t('docs.download') }}</a>
              <iframe
                v-if="showPreview && file.previewUrl"
                class="mt-4 h-96 w-full rounded-lg border border-line"
                sandbox="allow-scripts"
                referrerpolicy="no-referrer"
                :src="file.previewUrl"
                :title="t('docs.openSandbox')"
              />
            </div>
            <pre v-else-if="file.body" class="mt-4 overflow-auto text-sm whitespace-pre-wrap">{{
              file.body
            }}</pre>
            <a v-else class="mt-4 inline-block text-sm" :href="file.downloadUrl">{{
              t('docs.download')
            }}</a>
          </article>
        </AsyncState>
      </section>
    </div>
    <Sheet :open="creating" :title="t('docs.create')" @close="creating = false">
      <form id="create-doc" class="grid gap-3" @submit.prevent="create">
        <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
        <Label for="doc-path">{{ t('docs.path') }}</Label>
        <Input id="doc-path" v-model="form.path" required />
        <Label for="doc-title">{{ t('docs.name') }}</Label>
        <Input id="doc-title" v-model="form.title" required />
        <Label for="doc-body">{{ t('docs.body') }}</Label>
        <Textarea id="doc-body" v-model="form.body" rows="8" />
      </form>
      <template #footer>
        <Button variant="ghost" type="button" @click="creating = false">{{
          t('actions.cancel')
        }}</Button>
        <Button type="submit" form="create-doc">{{ t('docs.create') }}</Button>
      </template>
    </Sheet>
  </ListPage>
</template>
