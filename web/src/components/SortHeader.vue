<script setup lang="ts">
defineProps<{ order: 'none' | 'ascending' | 'descending' }>()
defineEmits<{ sort: [] }>()
</script>

<template>
  <th class="p-2" :aria-sort="order">
    <button type="button" @click="$emit('sort')">
      <slot />
    </button>
  </th>
</template>
