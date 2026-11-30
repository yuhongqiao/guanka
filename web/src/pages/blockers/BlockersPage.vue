<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, call } from '@/api/client'
import { invalidateProject } from '@/api/query'
import AsyncState from '@/components/AsyncState.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import Label from '@/components/ui/label.vue'
import Textarea from '@/components/ui/textarea.vue'
import { errorText } from '@/lib/errors'

const route = useRoute()
const { t } = useI18n()
const project = computed(() => String(route.params.project))
const formError = ref('')
const summary = ref('')
const waiting = ref('')
const requirements = ref('')
const decisionSummary = ref('')
const decisionReason = ref('')
const decisionImpact = ref('')

const blockers = useQuery({
  queryKey: computed(() => ['projects', project.value, 'blockers']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/blockers', { params: { path: { project: project.value } } }),
    ),
})
const decisions = useQuery({
  queryKey: computed(() => ['projects', project.value, 'decisions']),
  queryFn: () =>
    call(
      api.GET('/api/projects/{project}/decisions', {
        params: { path: { project: project.value }, query: { limit: '50', offset: '0' } },
      }),
    ),
})

const pending = computed(() => blockers.isPending.value || decisions.isPending.value)
const loadError = computed(() => blockers.error.value ?? decisions.error.value)

async function report() {
  formError.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/blockers', {
        params: { path: { project: project.value } },
        body: {
          summary: summary.value,
          ...(waiting.value ? { waitingOn: waiting.value } : {}),
          requirements: requirements.value
            .split('\n')
            .map((line) => line.trim())
            .filter(Boolean),
        },
      }),
    )
    summary.value = ''
    waiting.value = ''
    requirements.value = ''
    await invalidateProject(project.value)
  } catch (err) {
    formError.value = errorText((key, values) => String(t(key, values ?? {})), err)
  }
}

async function clear(id: string) {
  if (!window.confirm(String(t('blockers.clear')))) return
  formError.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
        params: { path: { project: project.value, blockerId: id } },
      }),
    )
    await invalidateProject(project.value)
  } catch (err) {
    formError.value = errorText((key, values) => String(t(key, values ?? {})), err)
  }
}

async function addDecision() {
  formError.value = ''
  try {
    await call(
      api.POST('/api/projects/{project}/decisions', {
        params: { path: { project: project.value } },
        body: {
          summary: decisionSummary.value,
          reason: decisionReason.value,
          ...(decisionImpact.value ? { impact: decisionImpact.value } : {}),
        },
      }),
    )
    decisionSummary.value = ''
    decisionReason.value = ''
    decisionImpact.value = ''
    await invalidateProject(project.value)
  } catch (err) {
    formError.value = errorText((key, values) => String(t(key, values ?? {})), err)
  }
}
</script>

<template>
  <section class="mx-auto max-w-3xl space-y-8 p-6">
    <h1 class="text-xl font-semibold">{{ t('blockers.title') }}</h1>
    <AsyncState
      :pending="pending"
      :error="loadError"
      @retry="
        () => {
          void blockers.refetch()
          void decisions.refetch()
        }
      "
    >
      <p v-if="(blockers.data.value?.items.length ?? 0) === 0">{{ t('states.empty') }}</p>
      <ul v-else class="space-y-3">
        <li
          v-for="item in blockers.data.value?.items ?? []"
          :key="item.id"
          class="rounded border p-3"
        >
          <p class="font-medium">{{ item.summary }}</p>
          <p class="text-sm text-neutral-600">
            {{ item.waitingOn }} {{ item.requirements.join(' ') }}
          </p>
          <Button
            v-if="item.status === 'open'"
            class="mt-2"
            variant="ghost"
            @click="clear(item.id)"
          >
            {{ t('blockers.clear') }}
          </Button>
        </li>
      </ul>
      <form class="space-y-2" @submit.prevent="report">
        <Label>{{ t('blockers.summary') }}</Label>
        <Input v-model="summary" name="summary" required />
        <Label>{{ t('blockers.waiting') }}</Label>
        <Input v-model="waiting" name="waiting" />
        <Label>{{ t('blockers.requirements') }}</Label>
        <Textarea v-model="requirements" name="requirements" rows="3" />
        <Button type="submit">{{ t('blockers.report') }}</Button>
      </form>
      <h2 class="text-lg font-medium">{{ t('blockers.decisions') }}</h2>
      <p v-if="(decisions.data.value?.items.length ?? 0) === 0">{{ t('states.empty') }}</p>
      <ul v-else class="space-y-3">
        <li v-for="item in decisions.data.value?.items ?? []" :key="item.id">
          <p class="font-medium">{{ item.summary }}</p>
          <p class="text-sm">{{ item.reason }}</p>
        </li>
      </ul>
      <form class="space-y-2" @submit.prevent="addDecision">
        <Label>{{ t('blockers.summary') }}</Label>
        <Input v-model="decisionSummary" name="decision-summary" required />
        <Label>{{ t('blockers.reason') }}</Label>
        <Input v-model="decisionReason" name="decision-reason" required />
        <Label>{{ t('blockers.impact') }}</Label>
        <Input v-model="decisionImpact" name="decision-impact" />
        <Button type="submit">{{ t('blockers.add') }}</Button>
      </form>
      <p v-if="formError" role="alert">{{ formError }}</p>
    </AsyncState>
  </section>
</template>
