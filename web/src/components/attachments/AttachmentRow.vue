<script setup lang="ts">
import { FileText, ImageOff, ZoomIn } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'
import ImagePreview from './ImagePreview.vue'
import { displayName } from './bodyImages'
import { showWhen } from '@/lib/date'

const props = defineProps<{
  file: File | components['schemas']['Attachment']
  href?: string
  gallery?: { src: string; name: string }[]
}>()
const { t } = useI18n()
const saved = computed(() => ('filename' in props.file ? props.file : null))
const name = computed(() =>
  'filename' in props.file ? displayName(props.file.filename) : props.file.name,
)
const size = computed(() => {
  const bytes = 'sizeBytes' in props.file ? props.file.sizeBytes : props.file.size
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
})
const preview = ref('')
const broken = ref(false)
const expanded = ref(false)
watch(
  () => [props.file, props.href] as const,
  ([file, href], _, cleanup) => {
    broken.value = false
    expanded.value = false
    if ('filename' in file) {
      preview.value = file.contentType.startsWith('image/') && href ? href : ''
      return
    }
    if (!file.type.startsWith('image/')) {
      preview.value = ''
      return
    }
    const url = URL.createObjectURL(file)
    preview.value = url
    cleanup(() => URL.revokeObjectURL(url))
  },
  { immediate: true },
)
</script>

<template>
  <li class="flex min-w-0 items-center gap-3 rounded-lg border border-line bg-white p-2 text-sm">
    <component
      :is="href ? 'a' : 'button'"
      v-if="preview && !broken"
      :type="href ? undefined : 'button'"
      :href="href"
      :target="href ? '_blank' : undefined"
      :rel="href ? 'noopener' : undefined"
      :data-testid="href ? 'attachment-image' : 'staged-image'"
      class="group relative shrink-0 cursor-zoom-in overflow-hidden rounded-md border border-line bg-canvas"
      :aria-label="t('attachments.previewName', { name })"
      @click.exact.prevent="expanded = true"
    >
      <img
        :src="preview"
        :alt="name"
        class="h-16 w-24 object-contain"
        loading="lazy"
        decoding="async"
        @error="broken = true"
      />
      <span
        class="absolute right-0 bottom-0 rounded-tl bg-white/90 p-0.5 text-muted group-hover:text-primary"
        ><ZoomIn :size="16" aria-hidden="true"
      /></span>
    </component>
    <div v-else class="grid size-10 shrink-0 place-items-center rounded-md bg-canvas text-muted">
      <ImageOff v-if="broken" :size="18" aria-hidden="true" />
      <FileText v-else :size="18" aria-hidden="true" />
    </div>
    <div class="min-w-0 flex-1">
      <a
        v-if="href"
        class="block truncate text-primary hover:underline"
        :title="name"
        :href="href"
        :download="name"
        >{{ name }}</a
      >
      <span v-else class="block truncate font-medium" :title="name">{{ name }}</span>
      <p class="flex flex-wrap gap-x-2 text-xs text-muted">
        <span>{{ size }}</span>
        <template v-if="saved">
          <span class="truncate">{{ saved.uploaderName }}</span>
          <span>{{ showWhen(saved.createdAt, new Date(), t('time.yesterday')) }}</span>
        </template>
        <span v-if="broken">{{ t('attachments.unavailable') }}</span>
      </p>
    </div>
    <slot />
    <ImagePreview
      v-if="expanded"
      :preview="preview"
      :name="name"
      :gallery="gallery"
      :href="href"
      @close="expanded = false"
    />
  </li>
</template>
