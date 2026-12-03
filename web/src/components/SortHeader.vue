<script setup lang="ts">
import { ArrowDown, ArrowUp, ArrowUpDown } from '@lucide/vue'

defineProps<{ order: 'none' | 'ascending' | 'descending' }>()
defineEmits<{ sort: [] }>()
</script>

<template>
  <th class="sort-col p-2" :aria-sort="order">
    <button type="button" class="sort-button" @click="$emit('sort')">
      <slot />
      <!-- The mark keeps its width so the column does not jump when a direction appears. -->
      <span class="sort-mark" aria-hidden="true">
        <ArrowUp v-if="order === 'ascending'" class="sort-up" :size="12" :stroke-width="1.5" />
        <ArrowDown
          v-else-if="order === 'descending'"
          class="sort-down"
          :size="12"
          :stroke-width="1.5"
        />
        <ArrowUpDown v-else class="sort-hint" :size="12" :stroke-width="1.5" />
      </span>
    </button>
  </th>
</template>
