<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useQueryClient } from '@tanstack/vue-query'
import { api, call, ApiError } from '@/api/client'
import type { components } from '@/api/schema'
import ActorName from '@/components/ActorName.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import { confirm } from '@/lib/confirm'
import { showDate, showDateTime } from '@/lib/date'
import { plainError } from '@/lib/errors'
import { safeHref } from '@/lib/href'
import { succeeded } from '@/lib/toast'
import { useBugModules } from '@/pages/bugs/bug-modules'

const props = defineProps<{
  project: string
  item: components['schemas']['Requirement']
  humans: components['schemas']['Member'][]
  editable: boolean
}>()
defineEmits<{ move: []; edit: []; tasks: [] }>()
const { t } = useI18n()
const client = useQueryClient()
const { data: modules, error: moduleError, refetch } = useBugModules(() => props.project)
const phase = computed(() => props.item.phases.find((p) => p.phase === props.item.currentPhase))
const owner = computed(() => props.humans.find((m) => m.userId === props.item.ownerId))
const docHref = computed(() => safeHref(props.item.docPath))
const busy = ref(false)
const error = ref<unknown>()
type Field = 'ownerId' | 'priority' | 'moduleId' | 'dueOn'

// Native date controls can fire change for each digit, even for an unfinished year.
let typingDate = false
function finishDate(event: Event) {
  typingDate = false
  const input = event.target as HTMLInputElement
  const previous = props.item.dueOn ?? ''
  if (!input.validity.valid) input.value = previous
  else if (input.value !== previous) void save('dueOn', event)
}

async function save(field?: Field, event?: Event) {
  if (!props.editable || busy.value) return
  const { project, item } = props
  const input = event?.target as HTMLSelectElement | HTMLInputElement | undefined
  const value = input?.value
  if (
    !field &&
    !(await confirm({
      title: t('requirement.confirmBusiness'),
      body: t('requirement.businessHint', { code: item.code }),
      action: t('requirement.confirmBusiness'),
    }))
  )
    return
  busy.value = true
  error.value = null
  const params = { path: { project, req: item.code } }
  const rowVersion = item.rowVersion
  try {
    const updated = field
      ? await call(
          api.PATCH('/api/projects/{project}/requirements/{req}', {
            params,
            body: { rowVersion, [field]: value },
          }),
        )
      : await call(
          api.POST('/api/projects/{project}/requirements/{req}/business-confirmation', {
            params,
            body: { rowVersion },
          }),
        )
    client.setQueryData(['projects', project, 'requirement', item.code], updated)
    succeeded(t('actions.saved'))
    await client.invalidateQueries({
      queryKey: ['projects', project],
      predicate: (q) =>
        ['requirements', 'backlog', 'board', 'activity'].includes(String(q.queryKey[2])),
    })
  } catch (err) {
    if (input && field) input.value = props.item[field] ?? ''
    if (err instanceof ApiError && err.code === 'CONFLICT')
      await client.invalidateQueries({ queryKey: ['projects', project, 'requirement', item.code] })
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="metadata">
    <div class="flex items-center justify-between">
      <h2>{{ t('requirement.basic') }}</h2>
      <span v-if="item.closedAt" class="pill">{{ t('requirements.closed') }}</span>
      <span
        v-else-if="phase"
        class="rounded bg-primary-soft px-2 py-1 text-xs font-medium text-primary"
        >{{ t(`phase.${phase.phase}`) }} · {{ t(`status.${phase.status}`) }}</span
      >
      <span v-else class="pill">{{ t('requirements.finished') }}</span>
    </div>
    <fieldset :disabled="busy" class="mt-1 min-w-0">
      <label class="prop"
        ><span>{{ t('bugs.module') }}</span>
        <select
          v-if="editable"
          :aria-label="t('bugs.module')"
          :value="item.moduleId ?? ''"
          :disabled="!modules"
          @change="save('moduleId', $event)"
        >
          <option value="">{{ t('bugs.unclassified') }}</option>
          <option
            v-if="item.moduleId && !modules?.items.some((m) => m.id === item.moduleId)"
            :value="item.moduleId"
          >
            {{ item.moduleName }}
          </option>
          <option v-for="m in modules?.items" :key="m.id" :value="m.id">{{ m.name }}</option>
        </select>
        <span v-else>{{ item.moduleName || t('bugs.unclassified') }}</span>
      </label>
      <button
        v-if="moduleError && editable"
        class="text-xs text-danger"
        type="button"
        @click="refetch()"
      >
        {{ t('actions.retry') }}
      </button>
      <label class="prop"
        ><span>{{ t('requirement.owner') }}</span>
        <select
          v-if="editable"
          :aria-label="t('requirement.owner')"
          :value="item.ownerId ?? ''"
          @change="save('ownerId', $event)"
        >
          <option value="">{{ t('requirement.unassigned') }}</option>
          <option v-if="item.ownerId && !owner" :value="item.ownerId">
            {{ t('requirement.unrecorded') }}
          </option>
          <option v-for="m in humans" :key="m.id" :value="m.userId">{{ m.name }}</option>
        </select>
        <span v-else>{{ owner?.name || t('requirement.unassigned') }}</span>
      </label>
      <label class="prop"
        ><span>{{ t('priority.label') }}</span>
        <select
          v-if="editable"
          :aria-label="t('priority.label')"
          :value="item.priority"
          @change="save('priority', $event)"
        >
          <option v-for="level in ['high', 'medium', 'low']" :key="level" :value="level">
            {{ t(`priority.${level}`) }}
          </option>
        </select>
        <span v-else>{{ t(`priority.${item.priority}`) }}</span>
      </label>
      <div class="prop">
        <span>{{ t('requirements.version') }}</span>
        <button
          v-if="editable"
          type="button"
          class="text-primary hover:underline"
          @click="$emit('move')"
        >
          {{ item.version || t('requirements.pool') }}
        </button>
        <span v-else>{{ item.version || t('requirements.pool') }}</span>
      </div>
      <label class="prop"
        ><span>{{ t('requirement.dueOn') }}</span>
        <span v-if="editable" class="relative">
          <span
            aria-hidden="true"
            class="pointer-events-none absolute inset-y-0 right-8 flex items-center"
            >{{ item.dueOn || t('requirement.unplanned') }}</span
          >
          <input
            type="date"
            :aria-label="t('requirement.dueOn')"
            :value="item.dueOn ?? ''"
            @keydown="typingDate = true"
            @keydown.enter.prevent="($event.target as HTMLInputElement).blur()"
            @pointerdown="typingDate = false"
            @change="!typingDate && finishDate($event)"
            @blur="finishDate"
          />
        </span>
        <span v-else>{{ item.dueOn || t('requirement.unplanned') }}</span>
      </label>
    </fieldset>
    <Alert v-if="error" class="mt-2">{{ plainError(t, error) }}</Alert>
  </section>
  <section class="metadata">
    <div class="flex items-center justify-between">
      <h2>{{ t('requirement.origin') }}</h2>
      <button
        v-if="editable"
        :disabled="busy"
        type="button"
        class="text-xs text-primary hover:underline"
        @click="$emit('edit')"
      >
        {{ t('requirements.edit') }}
      </button>
    </div>
    <p class="prop" data-testid="req-raised">
      <span>{{ t('requirement.raisedBy') }}</span><span>{{
        item.raisedBy || t('requirement.unrecorded')
      }}</span>
    </p>
    <p v-if="item.source" class="prop">
      <span>{{ t('requirement.source') }}</span><span>{{
        t(`requirement.source${item.source[0]?.toUpperCase()}${item.source.slice(1)}`)
      }}</span>
    </p>
    <p v-if="item.registeredBy" class="prop">
      <span>{{ t('requirement.registered') }}</span><ActorName
        :name="item.registeredBy"
        :kind="item.registeredKind"
      />
    </p>
    <p v-if="item.createdAt" class="prop" data-testid="req-registered-at">
      <span>{{ t('requirement.registeredAt') }}</span><time>{{
        showDateTime(item.createdAt)
      }}</time>
    </p>
    <p v-if="item.updatedAt && item.updatedAt !== item.createdAt" class="prop">
      <span>{{ t('requirements.updated') }}</span><time>{{ showDateTime(item.updatedAt) }}</time>
    </p>
  </section>
  <section class="metadata">
    <div class="flex items-center justify-between gap-1">
      <h2>{{ t('requirement.business') }}</h2>
      <span v-if="item.businessConfirmedAt" class="text-sm font-medium text-success"
        >{{ item.businessConfirmedBy }} · {{ showDateTime(item.businessConfirmedAt) }}</span
      >
      <Button v-else-if="editable" variant="ghost" :disabled="busy" @click="save()">{{
        t('requirement.confirmBusiness')
      }}</Button>
      <span v-else class="text-xs text-muted">{{ t('requirement.pending') }}</span>
    </div>
    <div
      v-if="item.confirmedBy || item.confirmVia || item.confirmedAt"
      class="mt-2 rounded-md bg-canvas p-2"
    >
      <h3 class="text-xs font-medium">{{ t('requirement.external') }}</h3>
      <p v-if="item.confirmedBy" class="prop" data-testid="req-confirmed-by">
        <span>{{ t('requirement.confirmedBy') }}</span><span>{{ item.confirmedBy }}</span>
      </p>
      <p v-if="item.confirmVia" class="prop" data-testid="req-via">
        <span>{{ t('requirement.confirmVia') }}</span><span>{{ item.confirmVia }}</span>
      </p>
      <p v-if="item.confirmedAt" class="prop" data-testid="req-confirmed-at">
        <span>{{ t('requirement.confirmedAt') }}</span><span>{{ showDate(item.confirmedAt) }}</span>
      </p>
    </div>
  </section>
  <section class="metadata">
    <h2>{{ t('requirement.connections') }}</h2>
    <div class="mt-2 flex flex-wrap gap-2 text-sm text-primary">
      <RouterLink
        class="rounded bg-canvas px-2 py-1 hover:underline"
        :to="{ name: 'bugs', params: { project }, query: { requirement: item.code } }"
        >{{ t('requirement.bugs') }} {{ item.bugs?.total ?? 0 }}</RouterLink
      >
      <button
        type="button"
        class="rounded bg-canvas px-2 py-1 hover:underline"
        @click="$emit('tasks')"
      >
        {{ t('requirement.tasks') }} {{ item.taskCount }}
      </button>
      <RouterLink
        v-for="code in [item.related, ...(item.children ?? []).map((child) => child.code)].filter(
          Boolean,
        )"
        :key="code"
        class="rounded bg-canvas px-2 py-1 hover:underline"
        :to="{ name: 'requirement', params: { project, req: code } }"
        >{{ code }}</RouterLink
      >
    </div>
    <p v-if="item.deployments?.length" class="prop" data-testid="req-deployed">
      <span>{{ t('requirement.deployed') }}</span>
      <span
        ><span
          v-for="place in item.deployments"
          :key="place.environment + place.deployedAt"
          class="block"
          >{{
            t('requirement.deployedItem', {
              name: place.environment,
              date: showDate(place.deployedAt).slice(5, 10),
            })
          }}</span
        ></span
      >
    </p>
  </section>
  <details v-if="item.docPath || item.storyPoints != null" class="metadata">
    <summary class="cursor-pointer text-sm text-muted">{{ t('requirement.moreInfo') }}</summary>
    <p v-if="item.storyPoints != null" class="prop">
      <span>{{ t('requirement.points') }}</span><span>{{ item.storyPoints }}</span>
    </p>
    <p v-if="item.docPath" class="prop">
      <span>{{ t('requirement.doc') }}</span><a v-if="docHref" :href="docHref">{{ item.docPath }}</a
      ><span v-else>{{ item.docPath }}</span>
    </p>
  </details>
</template>

<style scoped>
.metadata {
  padding: 0.75rem 0;
  overflow-wrap: anywhere;
}
.metadata + .metadata {
  border-top: 1px solid var(--color-line);
}
.metadata h2 {
  font-size: 0.875rem;
  font-weight: 600;
}
.prop {
  border: 0;
  align-items: center;
  padding: 0.25rem 0;
  min-height: 2rem;
  font-size: 0.875rem;
}
.prop > :first-child {
  color: var(--color-muted);
}
.prop select,
.prop input {
  cursor: pointer;
  min-height: 1.75rem;
  border-radius: 0.25rem;
  max-width: 65%;
  text-align-last: right;
  padding: 0.25rem;
  height: 2rem;
  border: 1px solid transparent;
}
.prop select {
  padding-right: 2rem;
  text-overflow: ellipsis;
}
.prop input[type='date'] {
  max-width: 100%;
  width: 100%;
  background-color: transparent;
}
.prop input[type='date']:not(:focus) {
  color: transparent;
}
.prop span:has(> input:focus) > span {
  display: none;
}
.prop select:hover,
.prop input:hover {
  background-color: var(--color-primary-soft);
  border-color: var(--color-line);
}
</style>
