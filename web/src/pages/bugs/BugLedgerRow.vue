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
import BugReleaseStatus from './BugReleaseStatus.vue'

const {
  item,
  project,
  writable,
  fullText,
  fresh,
  selectable,
  releaseEnvironment = '',
} = defineProps<{
  item: components['schemas']['Bug']
  project: string
  writable: boolean
  selectable: boolean
  fresh: boolean
  fullText: boolean
  releaseEnvironment?: string
}>()
const draft = defineModel<string>('draft', { default: '' })
const selected = defineModel<string[]>('selected', { required: true })
const emit = defineEmits<{ action: [string]; module: [id: string] }>()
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
  // The editor uses #img- keys; imported screenshots can use attachment URLs.
  const raw = (item.steps ?? '')
    .replace(/!\[(?:\\.|[^\]\\\n])*\]\((?:\\.|[^()\\\n]|\([^()\n]*\))*\)/g, ' ')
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
        v-if="writable && selectable"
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
      <div v-if="item.version || item.attachmentCount" class="flex items-center gap-1.5 text-xs">
        <span v-if="item.version" class="subline max-w-22" :title="item.version">
          {{ item.version }}
        </span>
        <button
          v-if="item.attachmentCount"
          class="flex items-center gap-1 text-primary"
          :title="t('attachments.title')"
          :aria-label="t('attachments.title') + ' ' + item.attachmentCount"
          :aria-expanded="expanded"
          data-testid="bug-files"
          @click="expanded = !expanded"
        >
          <Paperclip :size="13" />{{ item.attachmentCount }}
        </button>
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
          <div class="[overflow-wrap:anywhere]">
            <button
              v-if="item.moduleId"
              type="button"
              class="mr-1.5 max-w-full truncate rounded-md bg-neutral-100 px-1.5 py-0.5 align-middle text-xs text-muted hover:text-primary"
              :title="item.moduleName"
              @click="emit('module', item.moduleId)"
            >
              {{ item.moduleName }}
            </button>
            <RouterLink
              class="quiet-link font-medium hover:text-primary"
              :to="`/projects/${project}/bugs/${item.code}`"
              >{{ item.title }}</RouterLink
            >
          </div>
          <button
            v-if="description"
            class="block w-full text-left text-[13px] leading-5 text-muted [overflow-wrap:anywhere] hover:text-primary"
            :aria-expanded="expanded"
            @click="expanded = !expanded"
          >
            <span :class="full ? 'whitespace-pre-wrap' : 'line-clamp-2'">{{ description }}</span>
          </button>
        </div>
      </div>
    </td>
    <td class="fit text-center">
      <div
        v-if="item.imageIds?.length"
        class="bug-thumbnails mx-auto grid auto-cols-fr grid-flow-col gap-1"
        :class="item.imageIds.length === 1 ? 'w-16' : 'w-24'"
      >
        <button
          v-for="(id, index) in item.imageIds"
          :key="id"
          type="button"
          data-testid="bug-thumbnail"
          class="grid h-10 cursor-zoom-in place-items-center overflow-hidden rounded border border-line bg-white text-muted hover:border-primary"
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
      </div>
      <span v-else class="text-muted">—</span>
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
      <button
        v-if="can('confirm')"
        class="mt-1 block text-xs text-primary hover:underline"
        @click="emit('action', 'confirm')"
      >
        {{ t('bugs.confirm') }}
      </button>
      <div
        v-else-if="item.status === 'active'"
        class="mt-1 max-w-24 truncate text-xs"
        :class="item.confirmedAt ? 'text-success' : 'text-muted'"
        :title="item.confirmerName"
      >
        {{ item.confirmedAt ? t('bugs.confirmed') : t('bugs.pending') }}
      </div>
      <div v-if="item.resolution" class="mt-1 text-xs text-muted">
        {{ t(`bugs.resolutionValue.${item.resolution}`) }}
        <span
          v-if="item.fixedVersion"
          class="block max-w-24 truncate text-success"
          :title="t('bugs.fixedVersion') + ' · ' + item.fixedVersion"
          >{{ item.fixedVersion }}</span
        >
      </div>
    </td>
    <td class="fit">
      <BugReleaseStatus
        :item="item"
        :environment="releaseEnvironment"
        @action="emit('action', $event)"
      />
    </td>
    <td class="fit">
      <div class="person-date">
        <div class="bug-creator max-w-22 truncate" :title="item.reporterName">
          <ActorName
            v-if="item.reporterName"
            :class="{ 'flex flex-col-reverse items-start': item.reporterKind === 'external' }"
            :name="item.reporterName"
            :kind="item.reporterKind"
            :owner="item.reporterOwner"
          />
          <span v-else class="text-muted">—</span>
        </div>
        <time
          class="ledger-date text-[13px] tabular-nums text-muted"
          :datetime="item.createdAt"
          :title="showDateTime(item.createdAt)"
          >{{ showDate(item.createdAt) }}</time
        >
      </div>
    </td>
    <td class="fit">
      <div class="person-date">
        <div class="bug-owner max-w-22 truncate" :title="item.assigneeName">
          <ActorName
            v-if="item.assigneeName"
            :class="{ 'flex flex-col-reverse items-start': item.assigneeKind === 'external' }"
            :name="item.assigneeName"
            :kind="item.assigneeKind"
            :owner="item.assigneeOwner"
          />
          <span v-else class="text-muted">—</span>
        </div>
        <div class="ledger-date text-[13px] tabular-nums">
          <span v-if="item.dueOn" :title="t('bugs.due')">{{ item.dueOn }}</span>
          <span v-if="item.resolvedAt" class="block text-success" :title="t('bug.resolved')">{{
            showDate(item.resolvedAt)
          }}</span>
          <span v-if="!item.dueOn && !item.resolvedAt" class="text-muted">—</span>
        </div>
      </div>
    </td>
    <td class="fit ledger-date text-[13px] text-muted" :title="showDateTime(item.updatedAt)">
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
      <div class="bug-actions flex items-center gap-2 text-[13px] text-primary">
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
          class="reactivate hover:underline"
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
    <td :colspan="writable ? 13 : 12">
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
            <span v-if="item.importSource"
              >{{ t('bug.importSource') }} · {{ item.importSource }} #{{ item.externalId }}</span
            >
            <span
              ><template v-if="item.importSource">{{ t('bug.created') }} </template
              >{{ showDateTime(item.createdAt) }}</span
            >
            <span>{{ t(`bugs.kindValue.${item.kind}`) }}</span>
            <span v-if="item.confirmedAt"
              >{{ t('bugs.confirmed') }} · {{ item.confirmerName }} ·
              {{ showDateTime(item.confirmedAt) }}</span
            >
            <span v-if="item.task">{{ t('bugs.task') }} · {{ item.task }}</span>
            <span v-if="item.resolverName || (item.importSource && item.resolvedAt)"
              >{{ t('bug.resolver') }} ·
              <ActorName
                v-if="item.resolverName"
                :name="item.resolverName"
                :kind="item.resolverKind"
                :owner="item.resolverOwner"
              />
              <span v-else>—</span>
              <template v-if="item.importSource"> · {{ showDateTime(item.resolvedAt) }}</template>
            </span>
            <span v-if="item.importSource && item.closedAt"
              >{{ t('bug.closer') }} ·
              <ActorName
                v-if="item.closerName"
                :name="item.closerName"
                :kind="item.closerKind"
                :owner="item.closerOwner"
              />
              <span v-else>—</span> · {{ showDateTime(item.closedAt) }}
            </span>
            <button
              v-if="can('copy')"
              class="ml-auto text-primary hover:underline"
              @click="emit('action', 'copy')"
            >
              {{ t('bugs.copy') }}
            </button>
            <button
              v-if="can('convert')"
              class="text-primary hover:underline"
              @click="emit('action', 'convert')"
            >
              {{ t('bugs.convert') }}
            </button>
            <RouterLink
              v-if="item.convertedRequirement"
              class="text-primary hover:underline"
              :to="'/projects/' + project + '/requirements/' + item.convertedRequirement"
              >{{ t('bugs.converted') }} · {{ item.convertedRequirement }}</RouterLink
            >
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
  width: 6.5rem;
  overflow-wrap: anywhere;
}
</style>
