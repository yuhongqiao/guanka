<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'

defineProps<{ preview: string; name: string; href?: string }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const original = ref(false)
</script>

<template>
  <Teleport to="body">
    <div class="image-preview">
      <Dialog open :title="t('attachments.preview')" @close="$emit('close')">
        <div class="max-h-[68dvh] overflow-auto rounded-md bg-canvas">
          <img
            :src="preview"
            :alt="name"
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
          <span class="mr-auto min-w-0 self-center truncate text-sm text-muted" :title="name">{{
            name
          }}</span>
          <Button variant="ghost" class="shrink-0" @click="original = !original">{{
            original ? t('attachments.fit') : t('attachments.original')
          }}</Button>
          <a
            v-if="href"
            class="shrink-0 self-center text-sm text-primary"
            :href="href"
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
</style>
