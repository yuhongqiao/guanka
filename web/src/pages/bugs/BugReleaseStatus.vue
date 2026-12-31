<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@/api/schema'
import { showDateTime } from '@/lib/date'

const props = defineProps<{ item: components['schemas']['Bug']; environment?: string }>()
const emit = defineEmits<{ action: [string] }>()
const { t } = useI18n()
const live = computed(() => props.item.releaseEnvironments ?? [])
const visible = computed(() =>
  props.environment ? live.value.filter((e) => e.id === props.environment) : live.value,
)
const state = computed(() =>
  visible.value.length
    ? 'published'
    : props.item.releaseStatus === 'unnecessary'
      ? 'unnecessary'
      : 'unpublished',
)
const names = computed(() =>
  live.value.map((e) => e.name + ' · ' + showDateTime(e.deployedAt)).join('\n'),
)
</script>
<template>
  <div class="flex flex-col items-start gap-1 text-xs">
    <button
      type="button"
      class="text-left hover:underline"
      :title="names || t('bugs.releaseHistory')"
      :aria-label="item.code + ' · ' + t('bugs.releaseHistory')"
      @click="emit('action', 'history')"
    >
      <span
        class="inline-flex items-center gap-1 font-medium"
        :class="
          state === 'published'
            ? 'text-success'
            : state === 'unpublished' && item.resolution === 'fixed'
              ? 'text-warning'
              : 'text-muted'
        "
      >
        <span class="size-1.5 rounded-full bg-current"></span>{{ t(`bugs.${state}`) }}
      </span>
      <span
        v-for="(env, i) in visible.slice(0, 2)"
        :key="env.id"
        class="flex max-w-24 gap-1 text-muted"
      >
        <span class="truncate">{{ env.name }}</span>
        <span v-if="i === 1 && visible.length > 2">+{{ visible.length - 2 }}</span>
      </span>
    </button>
    <button
      v-if="item.allowedActions.includes('release')"
      type="button"
      class="text-primary hover:underline"
      @click="emit('action', 'release')"
    >
      {{ t('bugs.recordRelease') }}
    </button>
  </div>
</template>
