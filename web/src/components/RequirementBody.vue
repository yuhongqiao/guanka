<script setup lang="ts">
import { ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import ImagePreview from './attachments/ImagePreview.vue'

const props = defineProps<{ html: string; images: Map<string, string> }>()
const { t } = useI18n()
const root = ref<HTMLDivElement>()
const preview = ref<{ src: string; name: string }>()

watchEffect(() => {
  if (!root.value) return
  // Keep server-sanitized Markdown inert until fragment URLs have been resolved.
  const template = document.createElement('template')
  template.innerHTML = props.html
  for (const img of template.content.querySelectorAll<HTMLImageElement>('img[src^="#img-"]')) {
    const src = props.images.get(img.getAttribute('src')!)
    if (!src) {
      img.replaceWith(document.createTextNode(t('attachments.unavailable')))
      continue
    }
    const name = img.alt
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'my-3 block max-w-full cursor-zoom-in'
    button.setAttribute('aria-label', t('attachments.previewName', { name }))
    button.onclick = () => {
      preview.value = { src, name }
    }
    const image = new Image()
    image.alt = name
    image.loading = 'lazy'
    image.decoding = 'async'
    image.className = 'max-h-[55dvh] rounded-md border object-contain'
    image.onerror = () => {
      button.replaceWith(document.createTextNode(t('attachments.unavailable')))
    }
    image.src = src
    button.append(image)
    img.replaceWith(button)
  }
  root.value.replaceChildren(template.content)
})
</script>
<template>
  <div v-bind="$attrs" ref="root" class="md-body mt-2 text-sm" />
  <ImagePreview
    v-if="preview"
    :preview="preview.src"
    :href="preview.src"
    :name="preview.name"
    @close="preview = undefined"
  />
</template>
