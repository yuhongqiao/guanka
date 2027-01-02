<script setup lang="ts">
defineProps<{ title: string; split?: boolean }>()
</script>

<template>
  <section class="workbench">
    <header class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <h1 class="flex flex-wrap items-center gap-2 text-xl font-semibold text-ink">
          {{ title }}
          <slot name="title-extra" />
        </h1>
        <slot name="subtitle" />
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <slot name="actions" />
      </div>
    </header>
    <div v-if="$slots.tabs" class="mb-4">
      <slot name="tabs" />
    </div>
    <div v-if="$slots.metrics" class="work-metrics mb-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      <slot name="metrics" />
    </div>
    <div
      class="grid"
      :class="
        split
          ? 'desk-grid'
          : 'items-start gap-6 lg:grid-cols-[minmax(0,1fr)_clamp(18rem,28%,24rem)]'
      "
    >
      <div class="min-w-0">
        <slot />
      </div>
      <aside class="min-w-0 space-y-4">
        <slot name="aside" />
      </aside>
    </div>
  </section>
</template>
