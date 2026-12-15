<script setup lang="ts">
defineProps<{ crumbs?: { label: string; to?: string }[] }>()
</script>

<template>
  <article class="work-detail">
    <nav v-if="crumbs?.length" class="mb-2 flex flex-wrap items-center gap-1 text-xs text-muted">
      <template v-for="(crumb, index) in crumbs" :key="`${crumb.label}-${index}`">
        <span v-if="index" aria-hidden="true">/</span>
        <RouterLink v-if="crumb.to" :to="crumb.to">{{ crumb.label }}</RouterLink>
        <span v-else>{{ crumb.label }}</span>
      </template>
    </nav>
    <header class="mb-4 flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <slot name="title" />
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <slot name="actions" />
      </div>
    </header>
    <slot name="steps" />
    <div
      class="mt-4 grid items-start gap-6"
      :class="{ 'lg:grid-cols-[minmax(0,1fr)_clamp(20rem,28%,25rem)]': $slots.aside }"
    >
      <div class="min-w-0" data-testid="detail-body">
        <slot />
      </div>
      <aside
        v-if="$slots.aside"
        class="min-w-0 rounded-lg border border-line bg-white px-5 py-2"
        data-testid="detail-aside"
      >
        <slot name="aside" />
      </aside>
    </div>
  </article>
</template>
