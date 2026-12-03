<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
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
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText } from '@/lib/errors'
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
const from = ref('1')
const to = ref('1')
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
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch">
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
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div class="doc-html rounded-lg border border-line bg-white p-4" v-html="doc.html" />
      <section v-if="doc.requirements.length" class="space-y-1">
        <h2 class="font-medium">{{ t('doc.requirements') }}</h2>
        <ul>
          <li v-for="item in doc.requirements" :key="item.code">
            <RouterLink class="underline" :to="`/projects/${project}/requirements/${item.code}`">
              {{ item.code }} {{ item.name }}
            </RouterLink>
          </li>
        </ul>
      </section>
      <AttachmentList :project="project" object-type="doc" :object-id="doc.id" />
      <section class="space-y-2">
        <h2 class="font-medium">{{ t('doc.history') }}</h2>
        <ul class="text-sm">
          <li v-for="item in versions ?? []" :key="item.number">
            {{ item.number }} · {{ item.title }} · {{ item.editorName }}
          </li>
        </ul>
        <div class="flex flex-wrap items-end gap-2">
          <Label for="ver-from">{{ t('doc.compare') }}</Label>
          <Input id="ver-from" v-model="from" class="w-20" />
          <Input id="ver-to" v-model="to" class="w-20" />
          <Button type="button" variant="ghost" @click="compare">{{ t('doc.compare') }}</Button>
        </div>
        <div v-if="compared" class="grid gap-3 md:grid-cols-2">
          <!-- eslint-disable vue/no-v-html -->
          <div class="doc-html rounded border bg-white p-3" v-html="compared.left.html" />
          <div class="doc-html rounded border bg-white p-3" v-html="compared.right.html" />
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
        class="doc-html rounded-lg border border-line bg-white p-4"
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

<style scoped>
.doc-html :deep(h1),
.doc-html :deep(h2) {
  font-weight: 600;
  margin: 0.5rem 0;
}
.doc-html :deep(p) {
  margin: 0.4rem 0;
}
.doc-html :deep(a) {
  text-decoration: underline;
}
.doc-html :deep(pre) {
  overflow: auto;
  background: var(--color-canvas);
  padding: 0.5rem;
}
</style>
