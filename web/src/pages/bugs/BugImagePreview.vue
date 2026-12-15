<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'
import { displayName, imageTypes } from '@/components/attachments/bodyImages'
import ImagePreview from '@/components/attachments/ImagePreview.vue'

const { project, item, imageId } = defineProps<{
  project: string
  item: components['schemas']['Bug']
  imageId: string
}>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const base = `/api/projects/${project}/attachments/`
const ids = item.imageIds ?? []
const { data } = useQuery({
  queryKey: ['attachments', project, 'bug', item.id],
  enabled: ids.length === 3 && (item.attachmentCount ?? 0) > ids.length,
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/attachments', {
        params: { path: { project }, query: { objectType: 'bug', objectId: item.id } },
        signal,
      }),
    ),
})
const gallery = computed(() => {
  if (data.value?.items.some((file) => file.id === imageId))
    return data.value.items
      .filter((file) => imageTypes.includes(file.contentType))
      .reverse()
      .map((file) => ({ src: base + file.id, name: displayName(file.filename) }))
  return ids.map((id, i) => ({
    src: base + id,
    name: t('bugs.screenshot', { code: item.code, index: i + 1 }),
  }))
})
</script>
<template>
  <ImagePreview
    :preview="base + imageId"
    :href="base + imageId"
    :name="item.code"
    :gallery="gallery"
    @close="$emit('close')"
  />
</template>
