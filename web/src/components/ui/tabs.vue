<script setup lang="ts">
import { TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { vTabRail } from '@/lib/motion'

defineProps<{ modelValue: string; tabs: { id: string; label: string }[] }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

function onChange(value: string | number) {
  emit('update:modelValue', String(value))
}
</script>

<template>
  <TabsRoot :model-value="modelValue" @update:model-value="onChange">
    <TabsList v-tab-rail="modelValue" class="tab-strip flex gap-2 border-b">
      <TabsTrigger
        v-for="tab in tabs"
        :key="tab.id"
        :value="tab.id"
        class="border-b-2 px-3 py-2 text-sm data-[state=active]:border-primary data-[state=active]:font-medium data-[state=active]:text-primary data-[state=inactive]:border-transparent data-[state=inactive]:text-muted"
        @click="emit('update:modelValue', tab.id)"
      >
        {{ tab.label }}
      </TabsTrigger>
    </TabsList>
  </TabsRoot>
</template>
