<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import ReasonDialog from '@/components/ReasonDialog.vue'
import StatusMark from '@/components/StatusMark.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText } from '@/lib/errors'
import { safeHref } from '@/lib/href'
import { canWork } from '@/lib/phases'

const route = useRoute()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const req = computed(() => String(route.params.req))
const error = ref<unknown>(null)
const name = ref('')
const priority = ref('medium')
const docPath = ref('')
const ownerId = ref('')
const comment = ref('')
const commentLimit = ref(50)
const summary = ref('')
const waiting = ref('')
const taskName = reactive<Record<string, string>>({})
const doneWhen = reactive<Record<string, string>>({})
const evidence = reactive<Record<string, string>>({})
const reasonOpen = ref(false)
const reason = ref('')
const reasonError = ref('')
const draftBase = ref<{
  code: string
  name: string
  priority: string
  docPath: string
  ownerId: string
} | null>(null)
const pendingAction = ref<null | {
  kind: 'skip' | 'force' | 'cancel'
  phase?: string
  taskId?: string
  rowVersion?: number
}>(null)

const {
  data: detail,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'requirement', req.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: req.value } },
      }),
    ),
})

watch(
  detail,
  (row) => {
    if (!row) return
    const base = draftBase.value
    const dirty =
      base !== null &&
      base.code === row.code &&
      (name.value !== base.name ||
        priority.value !== base.priority ||
        docPath.value !== base.docPath ||
        ownerId.value !== base.ownerId)
    if (dirty) return
    name.value = row.name
    priority.value = row.priority
    docPath.value = row.docPath
    ownerId.value = row.ownerId ?? ''
    draftBase.value = {
      code: row.code,
      name: name.value,
      priority: priority.value,
      docPath: docPath.value,
      ownerId: ownerId.value,
    }
  },
  { immediate: true },
)
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})
const { data: projectInfo } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'project']),
  queryFn: () =>
    call(api.GET('/api/projects/{project}', { params: { path: { project: project.value } } })),
})
const { data: tasks } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'tasks', { requirement: req.value }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks', {
        params: {
          path: { project: project.value },
          query: { requirement: req.value, limit: '200' },
        },
      }),
    ),
})
const { data: reviews } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'reviews', { requirement: req.value }]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/reviews', {
        params: { path: { project: project.value }, query: { requirement: req.value } },
      }),
    ),
})
const { data: comments } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'comments', req.value, commentLimit.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/comments', {
        params: {
          path: { project: project.value },
          query: { target: `requirement:${req.value}`, limit: String(commentLimit.value) },
        },
      }),
    ),
})

const humans = computed(() =>
  (members.value?.items ?? []).filter((item) => item.kind === 'human' && item.status === 'active'),
)
const docHref = computed(() => safeHref(docPath.value))
const links = computed(() =>
  (reviews.value?.items ?? []).flatMap((review) =>
    review.items
      .filter((item) => item.requirement === req.value)
      .flatMap((item) => item.links.map((link) => ({ review: review.id, link }))),
  ),
)
const worker = computed(() => canWork(projectInfo.value?.myRole))

async function refresh() {
  await invalidateProject(project.value)
}

async function save() {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: project.value, req: req.value } },
        body: {
          name: name.value,
          priority: priority.value,
          docPath: docPath.value,
          ownerId: ownerId.value,
          version: detail.value?.version ?? '',
        },
      }),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function start(phase: string, rowVersion: number) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/start', {
        params: { path: { project: project.value, req: req.value, phase } },
        body: { rowVersion, force: false, reason: '' },
      }),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

function ask(
  kind: 'skip' | 'force' | 'cancel',
  extra: { phase?: string; taskId?: string; rowVersion?: number },
) {
  pendingAction.value = { kind, ...extra }
  reason.value = ''
  reasonError.value = ''
  reasonOpen.value = true
}

async function confirmReason() {
  const action = pendingAction.value
  if (!action) return
  reasonError.value = ''
  try {
    if (action.kind === 'cancel' && action.taskId) {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/cancel', {
          params: { path: { project: project.value, taskId: action.taskId } },
          body: { rowVersion: action.rowVersion ?? 0, reason: reason.value },
        }),
      )
    } else if (action.kind === 'skip' && action.phase) {
      await call(
        api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/skip', {
          params: { path: { project: project.value, req: req.value, phase: action.phase } },
          body: { rowVersion: action.rowVersion ?? 0, force: false, reason: reason.value },
        }),
      )
    } else if (action.phase) {
      await call(
        api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/start', {
          params: { path: { project: project.value, req: req.value, phase: action.phase } },
          body: { rowVersion: action.rowVersion ?? 0, force: true, reason: reason.value },
        }),
      )
    }
    reasonOpen.value = false
    await refresh()
  } catch (err) {
    reasonError.value = errorText(translate, err)
  }
}

async function createTask(phase: string) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/requirements/{req}/tasks', {
        params: { path: { project: project.value, req: req.value } },
        body: { phase, name: taskName[phase] ?? '', doneWhen: doneWhen[phase] ?? '' },
      }),
    )
    taskName[phase] = ''
    doneWhen[phase] = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function taskAction(id: string, action: 'claim' | 'release' | 'complete') {
  error.value = null
  try {
    if (action === 'claim') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else if (action === 'release') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/release', {
          params: { path: { project: project.value, taskId: id } },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/complete', {
          params: { path: { project: project.value, taskId: id } },
          body: { evidence: evidence[id] ?? '' },
        }),
      )
      evidence[id] = ''
    }
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function reportBlocker() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/blockers', {
        params: { path: { project: project.value } },
        body: { summary: summary.value, waitingOn: waiting.value, requirements: [req.value] },
      }),
    )
    summary.value = ''
    waiting.value = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function clearBlocker(id: string) {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
        params: { path: { project: project.value, blockerId: id } },
      }),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function addComment() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/comments', {
        params: { path: { project: project.value } },
        body: { target: `requirement:${req.value}`, body: comment.value },
      }),
    )
    comment.value = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ProjectHeader :code="project" />
  <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
    <section v-if="detail" class="mx-auto max-w-4xl space-y-6 p-6">
      <h1 class="text-2xl font-semibold">{{ detail.code }} {{ detail.name }}</h1>
      <form v-if="worker" class="grid gap-3 rounded-lg border bg-white p-4" @submit.prevent="save">
        <Label for="req-name">{{ t('board.name') }}</Label>
        <Input id="req-name" v-model="name" />
        <Label for="req-priority">{{ t('priority.label') }}</Label>
        <Select id="req-priority" v-model="priority">
          <option value="low">{{ t('priority.low') }}</option>
          <option value="medium">{{ t('priority.medium') }}</option>
          <option value="high">{{ t('priority.high') }}</option>
        </Select>
        <Label for="req-doc">{{ t('requirement.doc') }}</Label>
        <Input id="req-doc" v-model="docPath" />
        <p v-if="docHref">
          <a class="text-sm underline" :href="docHref">{{ docPath }}</a>
        </p>
        <Label for="req-owner">{{ t('requirement.owner') }}</Label>
        <Select id="req-owner" v-model="ownerId">
          <option value="">{{ t('states.none') }}</option>
          <option v-for="member in humans" :key="member.id" :value="member.userId">
            {{ member.name }}
          </option>
        </Select>
        <Button type="submit">{{ t('actions.save') }}</Button>
      </form>
      <p v-else-if="docHref">
        <a :href="docHref">{{ docPath }}</a>
      </p>
      <p v-else>{{ docPath }}</p>
      <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
      <article
        v-for="phase in detail.phases"
        :key="phase.phase"
        class="rounded-lg border bg-white p-4"
      >
        <StatusMark :status="phase.status" :label="t(`phase.${phase.phase}`)" />
        <p v-if="phase.blockerSummary" class="text-sm">{{ phase.blockerSummary }}</p>
        <RouterLink
          v-if="phase.reviewId"
          class="text-sm underline"
          :to="`/projects/${project}/reviews/${phase.reviewId}`"
        >
          {{ t('requirement.reviews') }}
        </RouterLink>
        <div class="mt-2 flex flex-wrap gap-2">
          <Button
            v-if="phase.allowedActions.includes('start')"
            @click="start(phase.phase, phase.rowVersion)"
            >{{ t('actions.start') }}</Button
          >
          <Button
            v-if="phase.allowedActions.includes('force_start')"
            variant="ghost"
            @click="ask('force', { phase: phase.phase, rowVersion: phase.rowVersion })"
            >{{ t('actions.forceStart') }}</Button
          >
          <Button
            v-if="phase.allowedActions.includes('skip')"
            variant="ghost"
            @click="ask('skip', { phase: phase.phase, rowVersion: phase.rowVersion })"
            >{{ t('actions.skip') }}</Button
          >
        </div>
        <form
          v-if="phase.allowedActions.includes('create_task')"
          class="mt-3 grid gap-2"
          @submit.prevent="createTask(phase.phase)"
        >
          <Label :for="`task-${phase.phase}`">{{ t('requirement.taskName') }}</Label>
          <Input
            :id="`task-${phase.phase}`"
            :model-value="taskName[phase.phase] ?? ''"
            required
            @update:model-value="taskName[phase.phase] = $event"
          />
          <Label :for="`done-${phase.phase}`">{{ t('requirement.doneWhen') }}</Label>
          <Input
            :id="`done-${phase.phase}`"
            :model-value="doneWhen[phase.phase] ?? ''"
            required
            @update:model-value="doneWhen[phase.phase] = $event"
          />
          <Button type="submit">{{ t('actions.create') }}</Button>
        </form>
        <ul class="mt-3 space-y-2 text-sm">
          <li
            v-for="task in (tasks?.items ?? []).filter((item) => item.phase === phase.phase)"
            :key="task.id"
            class="rounded border p-2"
          >
            <p>{{ task.code }} {{ task.name }} · {{ t(`taskStatus.${task.status}`) }}</p>
            <p class="text-neutral-500">{{ task.doneWhen }}</p>
            <div class="mt-1 flex flex-wrap gap-2">
              <Button
                v-if="task.allowedActions.includes('claim')"
                @click="taskAction(task.id, 'claim')"
                >{{ t('actions.claim') }}</Button
              >
              <Button
                v-if="task.allowedActions.includes('release')"
                variant="ghost"
                @click="taskAction(task.id, 'release')"
                >{{ t('actions.release') }}</Button
              >
              <template v-if="task.allowedActions.includes('complete')">
                <Label :for="`evidence-${task.id}`">{{ t('requirement.evidence') }}</Label>
                <Input
                  :id="`evidence-${task.id}`"
                  :model-value="evidence[task.id] ?? ''"
                  @update:model-value="evidence[task.id] = $event"
                />
                <Button @click="taskAction(task.id, 'complete')">{{
                  t('actions.complete')
                }}</Button>
              </template>
              <Button
                v-if="task.allowedActions.includes('cancel')"
                variant="ghost"
                @click="ask('cancel', { taskId: task.id, rowVersion: task.rowVersion })"
                >{{ t('actions.cancel') }}</Button
              >
            </div>
          </li>
        </ul>
        <Button
          v-if="phase.blockerId && worker"
          class="mt-2"
          variant="ghost"
          @click="clearBlocker(phase.blockerId)"
          >{{ t('requirement.clear') }}</Button
        >
      </article>
      <form
        v-if="worker"
        class="space-y-2 rounded-lg border bg-white p-4"
        @submit.prevent="reportBlocker"
      >
        <h2 class="font-medium">{{ t('requirement.blocker') }}</h2>
        <Label for="block-summary">{{ t('requirement.summary') }}</Label>
        <Input id="block-summary" v-model="summary" />
        <Label for="block-wait">{{ t('requirement.waiting') }}</Label>
        <Input id="block-wait" v-model="waiting" />
        <Button type="submit">{{ t('actions.add') }}</Button>
      </form>
      <section>
        <h2 class="font-medium">{{ t('requirement.reviews') }}</h2>
        <ul class="mt-2 text-sm">
          <li v-for="review in reviews?.items ?? []" :key="review.id">
            <RouterLink :to="`/projects/${project}/reviews/${review.id}`"
              >{{ review.version }} · {{ t(`phase.${review.phase}`) }} ·
              {{ t(`reviewStatus.${review.status}`) }}</RouterLink
            >
          </li>
        </ul>
      </section>
      <section>
        <h2 class="font-medium">{{ t('requirement.links') }}</h2>
        <ul class="mt-2 text-sm">
          <li v-for="item in links" :key="`${item.review}-${item.link}`">
            <a v-if="safeHref(item.link)" :href="safeHref(item.link)">{{ item.link }}</a>
            <span v-else>{{ item.link }}</span>
          </li>
        </ul>
      </section>
      <section class="space-y-2">
        <h2 class="font-medium">{{ t('requirement.comments') }}</h2>
        <ul class="space-y-2 text-sm">
          <li
            v-for="item in comments?.items ?? []"
            :key="item.id"
            class="rounded border bg-white p-2"
          >
            <p class="text-neutral-500">{{ item.authorName }}</p>
            <p class="whitespace-pre-wrap">{{ item.body }}</p>
          </li>
        </ul>
        <Button
          v-if="(comments?.total ?? 0) > (comments?.items.length ?? 0)"
          variant="ghost"
          @click="commentLimit += 50"
          >{{ t('actions.more') }}</Button
        >
        <form v-if="projectInfo?.myRole !== 'guest'" class="space-y-2" @submit.prevent="addComment">
          <Label for="comment">{{ t('requirement.comment') }}</Label>
          <Textarea id="comment" v-model="comment" rows="3" />
          <Button type="submit">{{ t('actions.add') }}</Button>
        </form>
      </section>
      <ReasonDialog
        v-model:open="reasonOpen"
        v-model:reason="reason"
        :title="t('requirement.reason')"
        :error="reasonError"
        @confirm="confirmReason"
      />
    </section>
  </AsyncState>
</template>
