<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import AsyncState from '@/components/AsyncState.vue'
import RequirementBody from '@/components/RequirementBody.vue'
import { savedImages } from '@/components/attachments/bodyImages'
const props = defineProps<{ project: string; code: string; id: string }>()
const { t } = useI18n()
const {
  data: row,
  isPending,
  error,
  refetch,
} = useQuery({
  queryKey: computed(() => ['projects', props.project, 'requirement', props.code]),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/requirements/{req}', {
        params: { path: { project: props.project, req: props.code } },
        signal,
      }),
    ),
})
const files = useQuery({
  queryKey: computed(() => ['attachments', props.project, 'requirement', props.id]),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/attachments', {
        params: {
          path: { project: props.project },
          query: { objectType: 'requirement', objectId: props.id },
        },
        signal,
      }),
    ),
})
function retry() {
  void refetch()
  void files.refetch()
}
</script>
<template>
  <AsyncState
    :pending="isPending || files.isPending.value"
    :error="error || files.error.value"
    @retry="retry"
  >
    <div
      v-if="row"
      class="grid grid-cols-[minmax(0,2fr)_minmax(0,1fr)] gap-5 p-4 text-sm [overflow-wrap:anywhere]"
    >
      <div class="max-h-96 overflow-auto">
        <RequirementBody
          v-if="row.bodyHtml"
          :html="row.bodyHtml"
          :images="savedImages(project, files.data.value?.items)"
        />
        <p v-else class="whitespace-pre-wrap">{{ row.body || t('states.none') }}</p>
      </div>
      <div class="max-h-96 space-y-2 overflow-auto border-l border-line pl-4">
        <strong>{{ t('requirement.acceptance') }}</strong>
        <p class="whitespace-pre-wrap">{{ row.acceptance || t('states.none') }}</p>
        <p v-if="row.testEnvironment">
          {{ t('requirements.environment') }} · {{ row.testEnvironment }}
        </p>
        <p v-if="row.handoffNote" class="whitespace-pre-wrap">{{ row.handoffNote }}</p>
      </div>
    </div>
  </AsyncState>
</template>
