<script setup lang="ts">
defineProps<{ modelValue: string; tabs: { id: string; label: string }[] }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()
</script>

<template>
  <div class="flex gap-2 border-b">
    <button
      v-for="tab in tabs"
      :key="tab.id"
      type="button"
      class="border-b-2 px-3 py-2 text-sm"
      :class="
        tab.id === modelValue
          ? 'border-neutral-900 font-medium'
          : 'border-transparent text-neutral-500'
      "
      @click="emit('update:modelValue', tab.id)"
    >
      {{ tab.label }}
    </button>
  </div>
</template>
