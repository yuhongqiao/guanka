<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import AttachmentList from '@/components/attachments/AttachmentList.vue'
import AsyncState from '@/components/AsyncState.vue'
import ProjectHeader from '@/components/ProjectHeader.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Select from '@/components/ui/select.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText } from '@/lib/errors'

const route = useRoute()
const queryClient = useQueryClient()
const { t } = useI18n()
const translate = (key: string, values?: Record<string, unknown>) => String(t(key, values ?? {}))
const project = computed(() => String(route.params.project))
const taskId = computed(() => String(route.params.taskId))
const error = ref<unknown>(null)
const evidence = ref('')
const showAssign = ref(false)
const showCancel = ref(false)
const assignee = ref('')
const reason = ref('')
const effort = reactive({ hours: '', spentOn: '', remaining: '', note: '' })
const plan = reactive({ priority: '3', due: '', estimate: '' })

const {
  data: task,
  isPending,
  error: loadError,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', project.value, 'task', taskId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks/{taskId}', {
        params: { path: { project: project.value, taskId: taskId.value } },
      }),
    ),
})
const { data: efforts } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'efforts', taskId.value]),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/tasks/{taskId}/efforts', {
        params: { path: { project: project.value, taskId: taskId.value } },
      }),
    ),
})
const { data: members } = useQuery({
  queryKey: computed(() => ['projects', project.value, 'members']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/members', { params: { path: { project: project.value } } }),
    ),
})

const people = computed(() =>
  (members.value?.items ?? []).filter((item) => item.status === 'active'),
)
const rows = computed(() => efforts.value ?? [])

watch(
  task,
  (value) => {
    if (!value) return
    plan.priority = String(value.priority)
    plan.due = value.dueOn ?? ''
    plan.estimate = value.estimateHours == null ? '' : String(value.estimateHours)
  },
  { immediate: true },
)

function allows(action: string) {
  return task.value?.allowedActions.includes(action) ?? false
}

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['projects', project.value] })
}

async function savePlan() {
  error.value = null
  try {
    await call(
      api.PATCH('/api/projects/{project}/tasks/{taskId}', {
        params: { path: { project: project.value, taskId: taskId.value } },
        body: {
          priority: Number(plan.priority),
          dueOn: plan.due,
          clearDue: plan.due === '',
          estimateHours: plan.estimate === '' ? undefined : Number(plan.estimate),
          clearEstimate: plan.estimate === '',
        },
      }),
    )
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function logEffort() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/efforts', {
        params: { path: { project: project.value, taskId: taskId.value } },
        body: {
          hours: Number(effort.hours),
          ...(effort.spentOn ? { spentOn: effort.spentOn } : {}),
          ...(effort.note ? { note: effort.note } : {}),
          ...(effort.remaining === '' ? {} : { remainingHours: Number(effort.remaining) }),
        },
      }),
    )
    effort.hours = ''
    effort.remaining = ''
    effort.note = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function assign() {
  error.value = null
  try {
    const userId = assignee.value.startsWith('user:') ? assignee.value.slice(5) : ''
    const agentId = assignee.value.startsWith('agent:') ? assignee.value.slice(6) : ''
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/assign', {
        params: { path: { project: project.value, taskId: taskId.value } },
        body: {
          ...(userId ? { userId } : {}),
          ...(agentId ? { agentId } : {}),
        },
      }),
    )
    showAssign.value = false
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function act(action: 'claim' | 'release' | 'complete') {
  error.value = null
  try {
    if (action === 'claim') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/claim', {
          params: { path: { project: project.value, taskId: taskId.value } },
        }),
      )
    } else if (action === 'release') {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/release', {
          params: { path: { project: project.value, taskId: taskId.value } },
        }),
      )
    } else {
      await call(
        api.POST('/api/projects/{project}/tasks/{taskId}/complete', {
          params: { path: { project: project.value, taskId: taskId.value } },
          body: evidence.value ? { evidence: evidence.value } : {},
        }),
      )
      evidence.value = ''
    }
    await refresh()
  } catch (err) {
    error.value = err
  }
}

async function cancel() {
  error.value = null
  try {
    await call(
      api.POST('/api/projects/{project}/tasks/{taskId}/cancel', {
        params: { path: { project: project.value, taskId: taskId.value } },
        body: { rowVersion: task.value?.rowVersion ?? 0, reason: reason.value },
      }),
    )
    showCancel.value = false
    reason.value = ''
    await refresh()
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <ProjectHeader :code="project" />
  <section class="mx-auto max-w-5xl space-y-6 p-6">
    <RouterLink class="text-sm underline" :to="`/projects/${project}/tasks`">{{
      t('task.back')
    }}</RouterLink>
    <AsyncState :pending="isPending" :error="loadError" @retry="refetch()">
      <div v-if="task" class="grid gap-6 md:grid-cols-[minmax(0,1fr)_18rem]">
        <div class="space-y-4">
          <h1 class="text-2xl font-semibold">{{ task.code }} {{ task.name }}</h1>
          <p class="whitespace-pre-wrap text-sm">{{ task.doneWhen }}</p>
          <p v-if="task.evidence" class="whitespace-pre-wrap text-sm text-neutral-600">
            {{ task.evidence }}
          </p>
          <h2 class="text-lg font-medium">{{ t('task.efforts') }}</h2>
          <p v-if="rows.length === 0" class="text-sm text-neutral-500">{{ t('task.noEffort') }}</p>
          <table v-else class="w-full text-sm">
            <thead>
              <tr class="border-b text-left">
                <th class="p-2">{{ t('task.date') }}</th>
                <th class="p-2">{{ t('task.who') }}</th>
                <th class="p-2">{{ t('task.hours') }}</th>
                <th class="p-2">{{ t('task.remaining') }}</th>
                <th class="p-2">{{ t('task.note') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="entry in rows" :key="entry.id" class="border-b">
                <td class="p-2">{{ entry.spentOn }}</td>
                <td class="p-2">{{ entry.actorName }}</td>
                <td class="p-2">{{ entry.hours }}</td>
                <td class="p-2">{{ entry.remainingHours ?? '—' }}</td>
                <td class="p-2">{{ entry.note }}</td>
              </tr>
            </tbody>
          </table>
          <form v-if="allows('log_effort')" class="grid gap-2" @submit.prevent="logEffort">
            <h3 class="font-medium">{{ t('task.log') }}</h3>
            <Label for="effort-hours">{{ t('task.hours') }}</Label>
            <Input id="effort-hours" v-model="effort.hours" required />
            <Label for="effort-date">{{ t('task.date') }}</Label>
            <Input id="effort-date" v-model="effort.spentOn" type="date" />
            <Label for="effort-left">{{ t('task.remaining') }}</Label>
            <Input id="effort-left" v-model="effort.remaining" />
            <Label for="effort-note">{{ t('task.note') }}</Label>
            <Input id="effort-note" v-model="effort.note" />
            <Button type="submit">{{ t('task.log') }}</Button>
          </form>
        </div>
        <aside class="space-y-3 rounded-lg border bg-white p-4 text-sm">
          <p>
            {{ t(`taskStatus.${task.status}`) }}
            <span v-if="task.overdue" class="text-red-700"> · {{ t('tasks.overdue') }}</span>
          </p>
          <p>{{ task.requirement || task.version }} · {{ t(`phase.${task.phase}`) }}</p>
          <p>{{ task.assigneeName || t('tasks.unassigned') }}</p>
          <p>
            {{ t('tasks.estimate') }} {{ task.estimateHours ?? '—' }} · {{ t('tasks.spent') }}
            {{ task.spentHours ?? '—' }} · {{ t('tasks.remaining') }}
            {{ task.remainingHours ?? '—' }}
          </p>
          <Alert v-if="error">{{ errorText(translate, error) }}</Alert>
          <div class="flex flex-wrap gap-2">
            <Button v-if="allows('claim')" @click="act('claim')">{{ t('actions.claim') }}</Button>
            <Button v-if="allows('release')" variant="ghost" @click="act('release')">{{
              t('actions.release')
            }}</Button>
            <Button v-if="allows('assign')" variant="ghost" @click="showAssign = true">{{
              t('task.assign')
            }}</Button>
            <Button v-if="allows('cancel')" variant="ghost" @click="showCancel = true">{{
              t('actions.cancel')
            }}</Button>
          </div>
          <form v-if="allows('complete')" class="grid gap-2" @submit.prevent="act('complete')">
            <Label for="task-evidence">{{ t('task.evidence') }}</Label>
            <Textarea id="task-evidence" v-model="evidence" />
            <Button type="submit">{{ t('actions.complete') }}</Button>
          </form>
          <form v-if="allows('edit')" class="grid gap-2" @submit.prevent="savePlan">
            <h2 class="font-medium">{{ t('task.plan') }}</h2>
            <Label for="plan-priority">{{ t('tasks.priority') }}</Label>
            <Select id="plan-priority" v-model="plan.priority">
              <option v-for="n in [1, 2, 3, 4]" :key="n" :value="String(n)">{{ n }}</option>
            </Select>
            <Label for="plan-due">{{ t('tasks.due') }}</Label>
            <Input id="plan-due" v-model="plan.due" type="date" />
            <Label for="plan-estimate">{{ t('tasks.estimate') }}</Label>
            <Input id="plan-estimate" v-model="plan.estimate" />
            <Button type="submit">{{ t('actions.save') }}</Button>
          </form>
        </aside>
      </div>
    </AsyncState>
    <AttachmentList v-if="task" :project="project" object-type="task" :object-id="task.id" />
  </section>

  <Dialog :open="showAssign" :title="t('task.assign')" @close="showAssign = false">
    <form class="grid gap-3" @submit.prevent="assign">
      <Select v-model="assignee">
        <option value="">{{ t('tasks.unassigned') }}</option>
        <option
          v-for="member in people"
          :key="member.id"
          :value="member.kind === 'agent' ? `agent:${member.agentId}` : `user:${member.userId}`"
        >
          {{ member.name }}
        </option>
      </Select>
      <Button type="submit">{{ t('task.assign') }}</Button>
    </form>
  </Dialog>

  <Dialog :open="showCancel" :title="t('task.cancel')" @close="showCancel = false">
    <form class="grid gap-3" @submit.prevent="cancel">
      <Label for="cancel-reason">{{ t('task.reason') }}</Label>
      <Textarea id="cancel-reason" v-model="reason" />
      <Button type="submit">{{ t('actions.cancel') }}</Button>
    </form>
  </Dialog>
</template>
