<script setup lang="ts">
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import { prefersReducedMotion } from '@/lib/motion'

const props = defineProps<{
  preview: string
  name: string
  href?: string
  gallery?: { src: string; name: string }[]
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const open = ref(true)
// Capture the opener before the dialog receives focus. Never zoom to an unrelated image.
const thumb = document.activeElement?.matches('button, a')
  ? document.activeElement.querySelector('img')
  : null
const rect = thumb?.getBoundingClientRect()
const origin =
  rect?.width && rect.height
    ? {
        '--preview-x': rect.x + rect.width / 2 - window.innerWidth / 2 + 'px',
        '--preview-y': rect.y + rect.height / 2 - window.innerHeight / 2 + 'px',
        '--preview-scale': Math.min(0.8, rect.width / Math.min(1080, window.innerWidth)),
      }
    : undefined
function close() {
  if (!open.value) return
  if (prefersReducedMotion() || !origin || !thumb?.isConnected) emit('close')
  else open.value = false
}
const original = ref(false)
const selected = ref('')
const images = computed(() => props.gallery ?? [])
const index = computed(() =>
  images.value.findIndex((image) => image.src === (selected.value || props.preview)),
)
const current = computed(() => images.value[index.value])
const multiple = computed(() => index.value >= 0 && images.value.length > 1)

function step(direction: number) {
  if (!multiple.value) return
  const count = images.value.length
  selected.value = images.value[(index.value + direction + count) % count]!.src
  original.value = false
}
</script>

<template>
  <Teleport to="body">
    <div
      class="image-preview"
      :class="{ 'from-thumb': origin }"
      :style="origin"
      @keydown.left.exact.prevent="step(-1)"
      @keydown.right.exact.prevent="step(1)"
    >
      <Dialog :open="open" :title="t('attachments.preview')" @close="close" @closed="emit('close')">
        <div
          :key="current?.src ?? preview"
          class="max-h-[68dvh] overflow-auto rounded-md bg-canvas"
        >
          <img
            :src="current?.src ?? preview"
            :alt="current?.name ?? name"
            class="mx-auto"
            :class="
              original
                ? 'max-w-none cursor-zoom-out'
                : 'max-h-[68dvh] cursor-zoom-in object-contain'
            "
            @click="original = !original"
          />
        </div>
        <template #footer>
          <span
            class="mr-auto min-w-0 self-center truncate text-sm text-muted"
            :title="current?.name ?? name"
            >{{ current?.name ?? name }}</span
          >
          <div v-if="multiple" class="flex shrink-0 items-center gap-1">
            <button
              type="button"
              class="grid size-8 place-items-center rounded hover:bg-canvas"
              :title="t('attachments.previous')"
              :aria-label="t('attachments.previous')"
              @click="step(-1)"
            >
              <ChevronLeft :size="18" />
            </button>
            <span class="min-w-12 text-center text-sm tabular-nums" aria-live="polite"
              >{{ index + 1 }} / {{ images.length }}</span
            >
            <button
              type="button"
              class="grid size-8 place-items-center rounded hover:bg-canvas"
              :title="t('attachments.next')"
              :aria-label="t('attachments.next')"
              @click="step(1)"
            >
              <ChevronRight :size="18" />
            </button>
          </div>
          <Button variant="ghost" class="shrink-0" @click="original = !original">{{
            original ? t('attachments.fit') : t('attachments.original')
          }}</Button>
          <a
            v-if="href"
            class="shrink-0 self-center text-sm text-primary"
            :href="current?.src ?? href"
            target="_blank"
            rel="noopener"
            >{{ t('attachments.open') }}</a
          >
        </template>
      </Dialog>
    </div>
  </Teleport>
</template>

<style scoped>
.image-preview :deep(.dialog-panel) {
  width: 1080px;
}
@media (prefers-reduced-motion: no-preference) {
  .from-thumb :deep(.dialog-enter-active) {
    animation: preview-zoom var(--duration-drawer) var(--ease-enter);
  }
  .from-thumb :deep(.dialog-leave-active) {
    animation: preview-zoom var(--duration-pop) var(--ease-leave) reverse;
    transition: none;
    pointer-events: none;
  }
  @keyframes preview-zoom {
    from {
      opacity: 0;
      transform: translate(var(--preview-x), var(--preview-y)) scale(var(--preview-scale));
    }
    to {
      opacity: 1;
      transform: none;
    }
  }
}
</style>
