<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/button.vue'
import { pagerState } from '@/lib/list-query'

const props = withDefaults(
  defineProps<{
    offset: number
    total?: number | null
    pageSize?: number
    hasNext?: boolean
  }>(),
  { total: null, pageSize: 20, hasNext: undefined },
)
const emit = defineEmits<{ 'update:offset': [number] }>()
const { t } = useI18n()
const state = computed(() => pagerState(props.offset, props.total, props.pageSize, props.hasNext))

function go(next: number) {
  emit('update:offset', Math.max(0, next))
}
</script>

<template>
  <div v-if="state.visible" class="flex flex-wrap items-center gap-2" data-testid="list-pager">
    <Button
      variant="ghost"
      type="button"
      :disabled="state.page <= 1"
      @click="go(offset - state.pageSize)"
    >
      {{ t('nav.prev') }}
    </Button>
    <span>
      {{
        state.pages == null
          ? t('nav.pageOnly', { page: state.page })
          : t('nav.page', { page: state.page, pages: state.pages })
      }}
    </span>
    <Button
      variant="ghost"
      type="button"
      :disabled="state.last"
      @click="go(offset + state.pageSize)"
    >
      {{ t('nav.next') }}
    </Button>
  </div>
</template>
