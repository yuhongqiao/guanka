<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import DetailPage from '@/components/templates/DetailPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'
import { canEditDoc, projectWritable } from '@/lib/phases'

const route = useRoute()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const docId = computed(() => String(route.params.docId))
const error = ref<unknown>(null)
const editing = ref(false)
const previewHtml = ref('')
const from = ref('')
const to = ref('')
const compared = ref<{
  left: { html?: string; number: number }
  right: { html?: string; number: number }
} | null>(null)
const draft = reactive({ path: '', title: '', body: '' })

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const editor = computed(
  () => projectWritable(projectInfo.value?.status) && canEditDoc(projectInfo.value?.myRole),
)

const {
  data: doc,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'doc', docId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/docs/{docId}', {
        params: { path: { project: project.value, docId: docId.value } },
      }),
    ),
})
const { data: versions } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'doc-versions', docId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/docs/{docId}/versions', {
        params: { path: { project: project.value, docId: docId.value } },
      }),
    ),
})

watch(
  versions,
  (items) => {
    from.value = String(items?.at(-2)?.number ?? '')
    to.value = String(items?.at(-1)?.number ?? '')
    compared.value = null
  },
  { immediate: true },
)
watch([from, to], () => {
  compared.value = null
})

function startEdit() {
  if (!doc.value) return
  draft.path = doc.value.path
  draft.title = doc.value.title
  draft.body = doc.value.body
  previewHtml.value = ''
  error.value = null
  editing.value = true
}

async function preview() {
  error.value = null
  try {
    const result = await call(
      api.POST('/api/projects/{project}/docs/preview', {
        params: { path: { project: project.value } },
        body: { text: draft.body },
      }),
    )
    previewHtml.value = result.html
  } catch (err) {
    error.value = err
  }
}

async function save() {
  if (!doc.value) return
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/docs/{docId}', {
        params: { path: { project: project.value, docId: docId.value } },
        body: {
          path: draft.path,
          title: draft.title,
          body: draft.body,
          rowVersion: doc.value.rowVersion,
        },
      }),
    )
    editing.value = false
    succeeded(translate('actions.saved'))
    await queryClient.invalidateQueries({
      queryKey: ['projects', project.value, 'doc', docId.value],
    })
    await queryClient.invalidateQueries({
      queryKey: ['projects', project.value, 'doc-versions', docId.value],
    })
  } catch (err) {
    error.value = err
  }
}

async function compare() {
  error.value = null
  compared.value = null
  try {
    compared.value = await call(
      api.GET('/api/projects/{project}/docs/{docId}/compare', {
        params: {
          path: { project: project.value, docId: docId.value },
          query: { from: Number(from.value), to: Number(to.value) },
        },
      }),
    )
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <AsyncState
    :pending="isPending"
    :error="loadError"
    :missing-to="`/projects/${project}/docs`"
    :missing-label="t('doc.missingBack')"
    @retry="refetch"
  >
    <DetailPage v-if="doc" :crumbs="[{ label: t('doc.back'), to: `/projects/${project}/docs` }]">
      <template #title>
        <h1 class="text-xl font-semibold text-ink">{{ doc.title }}</h1>
        <p class="mt-1 text-sm text-muted">{{ doc.path }}</p>
      </template>
      <template #actions>
        <Button v-if="editor && !editing" variant="ghost" @click="startEdit">{{
          t('doc.edit')
        }}</Button>
      </template>
      <template #aside>
        <p class="py-3 text-sm text-muted">{{ doc.path }}</p>
      </template>
      <Alert v-if="error">{{ plainError(translate, error) }}</Alert>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div class="md-body rounded-lg border border-line bg-white p-4" v-html="doc.html" />
      <section v-if="doc.requirements.length" class="space-y-1">
        <h2 class="font-medium">{{ t('doc.requirements') }}</h2>
        <ul>
          <li v-for="item in doc.requirements" :key="item.code">
            <RouterLink class="underline" :to="`/projects/${project}/requirements/${item.code}`">
              {{ item.code }}
              <span class="cell-clip" :title="item.name">{{ item.name }}</span>
            </RouterLink>
          </li>
        </ul>
      </section>
      <AttachmentList :project="project" object-type="doc" :object-id="doc.id" />
      <section class="space-y-2">
        <h2 class="font-medium">{{ t('doc.history') }}</h2>
        <ul class="text-sm">
          <li v-for="item in versions ?? []" :key="item.number">
            {{ item.number }} ·
            <span class="cell-clip" :title="item.title">{{ item.title }}</span>
            · {{ item.editorName }}
          </li>
        </ul>
        <div v-if="versions && versions.length > 1" class="flex flex-wrap items-end gap-2">
          <div class="space-y-1">
            <Label for="ver-from">{{ t('doc.from') }}</Label>
            <Select id="ver-from" v-model="from">
              <option v-for="item in versions" :key="item.number" :value="String(item.number)">
                v{{ item.number }}
              </option>
            </Select>
          </div>
          <div class="space-y-1">
            <Label for="ver-to">{{ t('doc.to') }}</Label>
            <Select id="ver-to" v-model="to">
              <option v-for="item in versions" :key="item.number" :value="String(item.number)">
                v{{ item.number }}
              </option>
            </Select>
          </div>
          <Button type="button" variant="ghost" :disabled="from === to" @click="compare">{{
            t('doc.compare')
          }}</Button>
        </div>
        <div v-if="compared" class="grid gap-3 md:grid-cols-2">
          <!-- eslint-disable vue/no-v-html -->
          <div
            v-for="side in [compared.left, compared.right]"
            :key="side.number"
            class="min-w-0 rounded border bg-white p-3"
          >
            <strong class="text-sm">v{{ side.number }}</strong>
            <div class="md-body" v-html="side.html" />
          </div>
          <!-- eslint-enable vue/no-v-html -->
        </div>
      </section>
    </DetailPage>
  </AsyncState>
  <Sheet :open="editing" :title="t('doc.edit')" @close="editing = false">
    <form id="edit-doc" class="grid gap-3" @submit.prevent="save">
      <Label for="edit-path">{{ t('doc.path') }}</Label>
      <Input id="edit-path" v-model="draft.path" required />
      <Label for="edit-title">{{ t('doc.title') }}</Label>
      <Input id="edit-title" v-model="draft.title" required />
      <Label for="edit-body">{{ t('doc.body') }}</Label>
      <Textarea id="edit-body" v-model="draft.body" rows="12" />
      <Button type="button" variant="ghost" @click="preview">{{ t('doc.preview') }}</Button>
      <!-- The server strips scripts before this HTML is returned. -->
      <!-- eslint-disable vue/no-v-html -->
      <div
        v-if="previewHtml"
        class="md-body rounded-lg border border-line bg-white p-4"
        v-html="previewHtml"
      />
      <!-- eslint-enable vue/no-v-html -->
    </form>
    <template #footer>
      <Button variant="ghost" type="button" @click="editing = false">{{
        t('actions.cancel')
      }}</Button>
      <Button type="submit" form="edit-doc">{{ t('actions.save') }}</Button>
    </template>
  </Sheet>
</template>
