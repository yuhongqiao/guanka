<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'

defineProps<{ clearable?: boolean }>()
const open = defineModel<boolean>('expanded', { default: false })
const emit = defineEmits<{ clear: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="filter-bar flex flex-wrap items-center gap-2">
    <slot />
    <div v-if="$slots.more" class="relative" @keydown.esc="open = false">
      <Button variant="ghost" :aria-expanded="open" type="button" @click="open = !open">{{
        t('nav.moreFilters')
      }}</Button>
      <div
        v-if="open"
        class="filter-more absolute left-0 z-20 mt-1 grid min-w-56 gap-2 rounded-lg border border-line bg-white p-3"
      >
        <slot name="more" />
      </div>
    </div>
    <button v-if="clearable" type="button" class="text-sm text-primary" @click="emit('clear')">
      {{ t('nav.clearFilters') }}
    </button>
  </div>
</template>
