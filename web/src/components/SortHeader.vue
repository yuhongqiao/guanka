<script setup lang="ts">
import SortButton from './SortButton.vue'

defineProps<{ order: 'none' | 'ascending' | 'descending' }>()
defineEmits<{ sort: [] }>()
</script>

<template>
  <th class="sort-col p-2" :aria-sort="order">
    <SortButton :order="order" @sort="$emit('sort')"><slot /></SortButton>
  </th>
</template>
