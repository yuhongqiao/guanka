<script setup lang="ts">
import { SlidersHorizontal, ChevronDown } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'

defineProps<{ clearable?: boolean }>()
const open = defineModel<boolean>('expanded', { default: false })
const emit = defineEmits<{ clear: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="filter-bar flex flex-wrap items-center gap-2" @keydown.esc="open = false">
    <slot />
    <Button
      v-if="$slots.more"
      variant="ghost"
      :aria-expanded="open"
      type="button"
      @click="open = !open"
    >
      <span class="flex items-center gap-2"
        ><SlidersHorizontal :size="15" aria-hidden="true" />
        {{ t('nav.moreFilters') }}
        <ChevronDown :size="14" :class="{ 'rotate-180': open }" aria-hidden="true"
      /></span>
    </Button>
    <button v-if="clearable" type="button" class="text-sm text-primary" @click="emit('clear')">
      {{ t('nav.clearFilters') }}
    </button>
    <div v-if="open && $slots.more" class="filter-more">
      <slot name="more" />
    </div>
  </div>
</template>
