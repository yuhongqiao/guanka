<script setup lang="ts">
defineProps<{
  title: string
  total?: number
  views?: { id: string; label: string }[]
  view?: string
}>()
defineEmits<{ 'update:view': [string] }>()
</script>

<template>
  <section class="space-y-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-xl font-semibold text-ink">
        {{ title }}
        <span v-if="total != null" class="ml-2 text-sm font-normal text-muted">{{ total }}</span>
      </h1>
      <div class="flex flex-wrap items-center gap-2">
        <slot name="actions" />
      </div>
    </header>
    <div v-if="views?.length" class="flex gap-4 border-b border-line" role="tablist">
      <button
        v-for="item in views"
        :key="item.id"
        type="button"
        role="tab"
        class="border-b-2 px-1 pb-2 text-sm"
        :class="
          view === item.id
            ? 'border-primary font-medium text-primary'
            : 'border-transparent text-muted'
        "
        :aria-selected="view === item.id"
        @click="$emit('update:view', item.id)"
      >
        {{ item.label }}
      </button>
    </div>
    <div v-if="$slots.filters">
      <slot name="filters" />
    </div>
    <div v-if="$slots.chips" class="flex flex-wrap gap-2">
      <slot name="chips" />
    </div>
    <div
      v-if="$slots.batch"
      class="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-white px-3 py-2"
    >
      <slot name="batch" />
    </div>
    <slot />
    <div v-if="$slots.pager" class="flex flex-wrap items-center justify-end gap-3 text-sm">
      <slot name="pager" />
    </div>
  </section>
</template>
