<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import RequestReviewDialog from '@/components/RequestReviewDialog.vue'
import Alert from '@/components/ui/alert.vue'
import Button from '@/components/ui/button.vue'
import Input from '@/components/ui/input.vue'
import { plainError } from '@/lib/errors'
import { succeeded } from '@/lib/toast'

const props = defineProps<{
  project: string
  item: components['schemas']['Requirement']
  canManage: boolean
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const phase = computed(() => props.item.phases.find((p) => p.phase === props.item.currentPhase))
const reviewing = ref(false)
const mode = ref<'skip' | 'block' | 'clear'>()
const note = ref('')
const error = ref<unknown>()
const busy = ref(false)
function done(message: string) {
  succeeded(t(message))
  emit('saved')
}
async function submit() {
  const current = phase.value
  if (!current || !mode.value || busy.value) return
  busy.value = true
  error.value = null
  const { project, item } = props
  try {
    if (mode.value === 'skip') {
      await call(
        api.POST('/api/projects/{project}/requirements/{req}/phases/{phase}/skip', {
          params: { path: { project, req: item.code, phase: current.phase } },
          body: { rowVersion: current.rowVersion, reason: note.value.trim() },
        }),
      )
      done('requirement.skipped')
    } else if (mode.value === 'block') {
      await call(
        api.POST('/api/projects/{project}/blockers', {
          params: { path: { project } },
          body: { requirements: [item.code], summary: note.value.trim() },
        }),
      )
      done('blockers.reported')
    } else if (current.blockerId) {
      await call(
        api.POST('/api/projects/{project}/blockers/{blockerId}/clear', {
          params: { path: { project, blockerId: current.blockerId } },
        }),
      )
      done('requirement.cleared')
    }
  } catch (err) {
    error.value = err
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div v-if="phase" class="space-y-2 px-4 py-3 text-sm whitespace-normal">
    <div class="flex flex-wrap items-center gap-3">
      <strong
        >{{ item.code }} · {{ t(`phase.${phase.phase}`) }} ·
        {{ t(`status.${phase.status}`) }}</strong
      >
      <template v-if="!mode">
        <Button v-if="phase.allowedActions.includes('request_review')" @click="reviewing = true">{{
          t('requirement.request')
        }}</Button>
        <RouterLink
          v-if="phase.reviewId"
          class="text-primary hover:underline"
          :to="`/projects/${project}/reviews/${phase.reviewId}`"
          >{{ t('requirements.reviewLink') }}</RouterLink
        >
        <Button
          v-if="phase.allowedActions.includes('report_blocker')"
          variant="ghost"
          @click="mode = 'block'"
          >{{ t('blockers.report') }}</Button
        >
        <Button
          v-if="phase.allowedActions.includes('clear_blocker')"
          variant="ghost"
          @click="mode = 'clear'"
          >{{ t('requirement.clear') }}</Button
        >
        <Button v-if="phase.allowedActions.includes('skip')" variant="ghost" @click="mode = 'skip'"
          >{{ t('actions.skip') }} · {{ t(`phase.${phase.phase}`) }}</Button
        >
      </template>
      <form v-else class="flex flex-1 flex-wrap items-center gap-2" @submit.prevent="submit">
        <span v-if="mode === 'clear'"
          >{{ phase.blockerSummary }} · {{ t('requirements.clearHint') }}</span
        >
        <Input
          v-else
          v-model="note"
          class="min-w-48 flex-1"
          :aria-label="t(mode === 'block' ? 'requirement.summary' : 'actions.reason')"
          :placeholder="t(mode === 'block' ? 'requirement.summary' : 'actions.reason')"
        />
        <Button type="submit" :pending="busy" :disabled="mode !== 'clear' && !note.trim()">{{
          t(
            mode === 'block'
              ? 'blockers.report'
              : mode === 'skip'
                ? 'actions.skip'
                : 'requirement.clear',
          )
        }}</Button>
      </form>
      <Button class="ml-auto" variant="ghost" :disabled="busy" @click="emit('close')">{{
        t('actions.cancel')
      }}</Button>
    </div>
    <Alert v-if="error">{{ plainError(t, error) }}</Alert>
    <Teleport to="body">
      <RequestReviewDialog
        :open="reviewing"
        :project="project"
        :version="item.version"
        :phase="phase.phase"
        :rows="[item]"
        :can-manage="canManage"
        @close="reviewing = false"
        @created="done('requirement.asked')"
      />
    </Teleport>
  </div>
</template>
