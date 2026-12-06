<script setup lang="ts">
defineProps<{ title: string }>()
</script>

<template>
  <section>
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
    <div v-if="$slots.metrics" class="mb-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      <slot name="metrics" />
    </div>
    <div class="grid items-start gap-6 lg:grid-cols-3">
      <div class="min-w-0 lg:col-span-2">
        <slot />
      </div>
      <aside class="min-w-0 space-y-4">
        <slot name="aside" />
      </aside>
    </div>
  </section>
</template>
