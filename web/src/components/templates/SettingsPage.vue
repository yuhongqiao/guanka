<template>
  <div class="grid items-start gap-6 lg:grid-cols-[12rem_minmax(0,1fr)]">
    <nav class="flex flex-col gap-1">
      <slot name="nav" />
    </nav>
    <div class="min-w-0 space-y-6">
      <slot />
    </div>
  </div>
</template>
