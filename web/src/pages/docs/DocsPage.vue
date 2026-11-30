<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import ListPage from '@/components/templates/ListPage.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Sheet from '@/components/ui/sheet.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText } from '@/lib/errors'
import { canEditDoc } from '@/lib/phases'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const error = ref<unknown>(null)
const creating = ref(false)
const form = reactive({ path: '', title: '', body: '' })

const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value]),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const editor = computed(() => canEditDoc(projectInfo.value?.myRole))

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

const groups = computed(() => {
  const map = new Map<string, { id: string; title: string; path: string }[]>()
  for (const doc of docs.value?.items ?? []) {
    const slash = doc.path.lastIndexOf('/')
    const dir = slash === -1 ? '' : doc.path.slice(0, slash)
    map.set(dir, [...(map.get(dir) ?? []), doc])
  }
  return [...map.entries()].sort(([a], [b]) => a.localeCompare(b, 'zh'))
})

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
    await queryClient.invalidateQueries({ queryKey: ['projects', project.value, 'docs'] })
    await router.push(`/projects/${project.value}/docs/${doc.id}`)
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ListPage :title="t('docs.title')" :total="docs?.total">
    <template v-if="editor" #actions>
      <Button @click="creating = true">{{ t('docs.create') }}</Button>
    </template>
    <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
    <div class="rounded-lg border border-line bg-white p-2">
      <AsyncState :pending="isPending" :error="loadError" @retry="refetch">
        <p v-if="(docs?.items.length ?? 0) === 0" class="empty-next m-2">
          {{ t('docs.empty') }}
        </p>
        <div v-for="[dir, items] in groups" :key="dir || 'root'" class="px-2 py-2">
          <h2 class="px-2 text-xs font-semibold text-muted">
            {{ dir || t('docs.root') }}
          </h2>
          <ul class="mt-1">
            <li v-for="doc in items" :key="doc.id">
              <RouterLink
                class="quiet-link flex items-baseline justify-between gap-3 rounded-lg px-2 py-2 no-underline hover:bg-canvas"
                :to="`/projects/${project}/docs/${doc.id}`"
              >
                <span class="font-medium text-ink">{{ doc.title }}</span>
                <span class="truncate text-xs text-muted">{{ doc.path }}</span>
              </RouterLink>
            </li>
          </ul>
        </div>
      </AsyncState>
    </div>
    <Sheet :open="creating" :title="t('docs.create')" @close="creating = false">
      <form class="grid gap-3" @submit.prevent="create">
        <Label for="doc-path">{{ t('docs.path') }}</Label>
        <Input id="doc-path" v-model="form.path" required />
        <Label for="doc-title">{{ t('docs.name') }}</Label>
        <Input id="doc-title" v-model="form.title" required />
        <Label for="doc-body">{{ t('docs.body') }}</Label>
        <Textarea id="doc-body" v-model="form.body" rows="8" />
        <Button type="submit">{{ t('docs.create') }}</Button>
      </form>
    </Sheet>
  </ListPage>
</template>
