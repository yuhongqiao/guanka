<script setup lang="ts">
import { ChevronRight, ImageOff, MessageSquarePlus, Paperclip, Pencil, Trash2 } from '@lucide/vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { api, call } from '@/api/client'
import RequirementBody from '@/components/RequirementBody.vue'
import type { components } from '@/api/schema'
import ActorName from '@/components/ActorName.vue'
import StatusIcon from '@/components/StatusIcon.vue'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import { showDate, showDateTime, showWhen } from '@/lib/date'
import BugImagePreview from './BugImagePreview.vue'
import BugComments from './BugComments.vue'
import BugQuickEdit from './BugQuickEdit.vue'

const { item, project, writable, fullText, fresh } = defineProps<{
  item: components['schemas']['Bug']
  project: string
  writable: boolean
  fresh: boolean
  fullText: boolean
}>()
const draft = defineModel<string>('draft', { default: '' })
const selected = defineModel<string[]>('selected', { required: true })
const emit = defineEmits<{ action: [string] }>()
const { t } = useI18n()
const expanded = ref(false)
const preview = ref<string>()
const broken = ref(new Set<string>())
function href(id: string) {
  return `/api/projects/${project}/attachments/${id}`
}
function imageName(index: number) {
  return t('bugs.screenshot', { code: item.code, index: index + 1 })
}
const editing = ref(false)
const attachments = ref<InstanceType<typeof AttachmentList>>()
async function openNote() {
  expanded.value = true
  await nextTick()
  document.getElementById(`comment-${item.id}`)?.focus()
}
const full = computed(() => fullText || expanded.value)
const can = (action: string) => writable && item.allowedActions?.includes(action)
const toggleLabel = computed(() =>
  expanded.value ? t('bugs.collapse', { code: item.code }) : t('bugs.expand', { code: item.code }),
)
const inline = computed(() => expanded.value && !!item.steps?.includes('](#img-'))
const { data: detail } = useQuery({
  queryKey: computed(() => ['projects', project, 'bug', item.code]),
  enabled: inline,
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/bugs/{bug}', {
        params: { path: { project, bug: item.code } },
        signal,
      }),
    ),
})
const description = computed(() => {
  const raw = (item.steps ?? '')
    .replace(/!\[(?:\\.|[^\]\\\n])*\]\(#img-[a-f0-9]{24}\)/g, ' ')
    .trim()
  if (!full.value || inline.value) {
    if (!raw.includes('**')) return raw
    const sections = raw.split(/(?=^\*\*[^\n]+\*\*\r?\n)/m)
    for (const key of ['bugs.actual', 'bugs.steps']) {
      for (const locale of ['zh-CN', 'en']) {
        const heading = '**' + t(key, {}, { locale }) + '**'
        const section = sections.find((s) => s.startsWith(heading))
        if (section) return section.slice(heading.length).trim()
      }
    }
  }
  return raw.replace(/^\*\*([^\n]+)\*\*\r?\n\r?\n/gm, '$1 · ')
})
</script>
<template>
  <tr class="border-b ledger-row" :class="{ 'row-fresh': fresh, highlight: expanded || editing }">
    <td class="fit">
      <input
        v-if="can('assign') || can('resolve')"
        v-model="selected"
        type="checkbox"
        :value="item.code"
        :aria-label="item.code"
      />
    </td>
    <td class="fit">
      <RouterLink
        class="font-medium text-primary hover:underline"
        :to="`/projects/${project}/bugs/${item.code}`"
        >{{ item.code }}</RouterLink
      >
      <div v-if="item.version" class="subline max-w-22 text-xs" :title="item.version">
        {{ item.version }}
      </div>
      <RouterLink
        v-if="item.requirement"
        class="block text-xs text-muted hover:underline"
        :to="`/projects/${project}/requirements/${item.requirement}`"
        >{{ item.requirement }}</RouterLink
      >
    </td>
    <td class="primary">
      <div class="flex items-start gap-1">
        <button
          class="toggle"
          :aria-label="toggleLabel"
          :aria-expanded="expanded"
          :title="toggleLabel"
          data-testid="expand-bug"
          @click="expanded = !expanded"
        >
          <ChevronRight :class="{ 'rotate-90': expanded }" :size="16" />
        </button>
        <div class="min-w-0 flex-1">
          <RouterLink
            class="cell-clip quiet-link font-medium hover:text-primary"
            :class="{ unfold: full }"
            :to="`/projects/${project}/bugs/${item.code}`"
            :title="item.title"
            >{{ item.title }}</RouterLink
          >
          <button
            v-if="description"
            class="block w-full text-left text-[13px] leading-5 text-muted [overflow-wrap:anywhere] hover:text-primary"
            :aria-expanded="expanded"
            @click="expanded = !expanded"
          >
            <span :class="full ? 'whitespace-pre-wrap' : 'line-clamp-2'">{{ description }}</span>
          </button>
          <div v-if="item.attachmentCount" class="mt-1 flex flex-wrap items-center gap-1.5">
            <button
              v-for="(id, index) in item.imageIds"
              :key="id"
              type="button"
              data-testid="bug-thumbnail"
              class="grid h-10 w-16 cursor-zoom-in place-items-center overflow-hidden rounded border border-line bg-white text-muted hover:border-primary"
              :aria-label="imageName(index)"
              :title="broken.has(id) ? t('attachments.unavailable') : imageName(index)"
              @click="preview = id"
            >
              <ImageOff v-if="broken.has(id)" :size="16" />
              <img
                v-else
                :src="href(id) + '?thumbnail=true'"
                alt=""
                class="h-full w-full object-contain"
                loading="lazy"
                decoding="async"
                @error="broken.add(id)"
              />
            </button>
            <BugImagePreview
              v-if="preview"
              :project="project"
              :item="item"
              :image-id="preview"
              @close="preview = undefined"
            />
            <button
              class="flex items-center gap-1 text-xs text-primary"
              :title="t('attachments.title')"
              data-testid="bug-files"
              @click="expanded = !expanded"
            >
              <Paperclip :size="13" />{{ item.attachmentCount }}
            </button>
          </div>
        </div>
      </div>
    </td>
    <td class="fit">
      <span class="sev" :class="`sev-${item.severity}`">{{ item.severity }}</span>
      {{ t(`bugs.severityLevel.${item.severity}`) }}
    </td>
    <td class="fit">
      <span class="priority" :data-level="item.priority">P{{ item.priority }}</span>
    </td>
    <td class="fit">
      <span class="status" :data-status="item.status"
        ><StatusIcon :status="item.status" />{{ t(`bugs.statusValue.${item.status}`) }}</span
      >
      <div v-if="item.resolution" class="mt-1 text-xs text-muted">
        {{ t(`bugs.resolutionValue.${item.resolution}`) }}
      </div>
    </td>
    <td class="fit">
      <div class="max-w-22 truncate" :title="item.assigneeName">
        <ActorName
          v-if="item.assigneeName"
          :name="item.assigneeName"
          :kind="item.assigneeKind"
          :owner="item.assigneeOwner"
        />
        <span v-else class="text-muted">—</span>
      </div>
    </td>
    <td class="fit text-[13px] tabular-nums">
      <span v-if="item.dueOn" :title="t('bugs.due')">{{ item.dueOn }}</span>
      <span v-if="item.resolvedAt" class="block text-success" :title="t('bug.resolved')">{{
        showDate(item.resolvedAt)
      }}</span>
      <span v-if="!item.dueOn && !item.resolvedAt" class="text-muted">—</span>
    </td>
    <td class="fit text-[13px] text-muted" :title="showDateTime(item.updatedAt)">
      {{ showWhen(item.updatedAt, new Date(), t('time.yesterday')) }}
    </td>
    <td>
      <button
        v-if="item.latestComment || writable"
        class="note text-left text-[13px] hover:text-primary"
        :title="draft || item.latestComment || t('bugs.note')"
        @click="openNote"
      >
        <span v-if="writable && draft" class="flex items-center gap-1 text-primary"
          ><Pencil :size="13" />{{ t('bugs.resume') }}</span
        >
        <span
          v-else-if="item.latestComment"
          :class="fullText ? 'whitespace-pre-wrap' : 'line-clamp-2'"
          >{{ item.latestComment }}</span
        >
        <span v-else class="flex items-center gap-1 text-muted"
          ><MessageSquarePlus :size="14" />{{ t('bugs.note') }}</span
        >
      </button>
      <span v-else>—</span>
    </td>
    <td v-if="writable" class="fit">
      <div class="flex items-center gap-2 text-[13px] text-primary">
        <button
          v-if="can('edit')"
          class="toggle"
          :title="t('bugs.quickEdit')"
          :aria-label="t('bugs.quickEdit')"
          :aria-expanded="editing"
          data-testid="quick-edit"
          @click="editing = !editing"
        >
          <Pencil :size="14" />
        </button>
        <button v-if="can('assign')" class="hover:underline" @click="emit('action', 'assign')">
          {{ t('bug.assign') }}
        </button>
        <button v-if="can('resolve')" class="hover:underline" @click="emit('action', 'resolve')">
          {{ t('bug.resolve') }}
        </button>
        <button
          v-if="can('close')"
          class="hover:underline"
          data-testid="verify-bug"
          @click="emit('action', 'close')"
        >
          {{ t('bug.close') }}
        </button>
        <button
          v-if="can('reactivate')"
          class="hover:underline"
          @click="emit('action', 'reactivate')"
        >
          {{ t('bug.reactivate') }}
        </button>
        <button
          v-if="can('delete')"
          type="button"
          class="grid size-6 place-items-center rounded text-muted hover:bg-red-50 hover:text-danger"
          :title="t('bug.delete')"
          :aria-label="t('bugs.deleteLabel', { code: item.code })"
          data-testid="delete-bug"
          @click="emit('action', 'delete')"
        >
          <Trash2 :size="15" />
        </button>
      </div>
    </td>
  </tr>
  <tr v-if="expanded || (editing && can('edit'))" class="border-b bg-canvas">
    <td :colspan="writable ? 11 : 10">
      <div class="space-y-3 px-4">
        <BugQuickEdit
          v-if="editing && can('edit')"
          :project="project"
          :item="item"
          @close="editing = false"
        />
        <template v-if="expanded">
          <div class="flex flex-wrap gap-4 text-[13px] text-muted [overflow-wrap:anywhere]">
            <span v-if="item.reporterName"
              >{{ t('bugs.reporter') }} ·
              <ActorName
                :name="item.reporterName"
                :kind="item.reporterKind"
                :owner="item.reporterOwner"
            /></span>
            <span>{{ showDateTime(item.createdAt) }}</span>
            <span>{{ t(`bugs.kindValue.${item.kind}`) }}</span>
            <span v-if="item.task">{{ t('bugs.task') }} · {{ item.task }}</span>
            <span v-if="item.resolverName">{{ t('bug.resolver') }} · {{ item.resolverName }}</span>
          </div>
          <RequirementBody
            v-if="inline && detail?.stepsHtml && attachments?.imageUrls"
            class="bug-steps max-h-[50dvh] overflow-auto rounded-lg border bg-white px-4 py-2"
            :html="detail.stepsHtml"
            :images="attachments.imageUrls"
          />
          <div class="grid grid-cols-2 gap-6" @paste="attachments?.paste($event)">
            <AttachmentList
              ref="attachments"
              :project="project"
              object-type="bug"
              :object-id="item.id"
              :paste-enabled="false"
            />
            <BugComments
              v-model="draft"
              :project="project"
              :code="item.code"
              :writable="writable"
              :input-id="`comment-${item.id}`"
            />
          </div>
        </template>
      </div>
    </td>
  </tr>
</template>
<style scoped>
.ledger-row.highlight > td {
  background: var(--color-primary-soft);
}
.toggle {
  display: inline-grid;
  place-items: center;
  width: 21px;
  height: 21px;
  color: var(--color-muted);
  border-radius: 4px;
}
.toggle:hover,
.toggle[aria-expanded='true'] {
  color: var(--color-primary);
  background: var(--color-primary-soft);
}
.cell-clip.unfold {
  white-space: normal;
  overflow-wrap: anywhere;
}
.priority {
  display: inline-block;
  min-width: 2rem;
  padding: 1px 6px;
  font-size: 13px;
  font-weight: 600;
  border-radius: 4px;
  background: var(--color-neutral-100);
  color: var(--color-muted);
}
.priority[data-level='1'] {
  color: var(--color-danger);
  background: #ffebe9;
}
.priority[data-level='2'] {
  color: #96470c;
  background: #fff2db;
}
.note {
  width: clamp(5rem, 8vw, 10rem);
  overflow-wrap: anywhere;
}
</style>
