<template>
  <details class="relative">
    <summary class="cursor-pointer list-none text-sm"><slot name="trigger" /></summary>
    <div class="absolute right-0 z-10 mt-1 min-w-40 rounded-lg border border-line bg-white p-1">
      <slot />
    </div>
  </details>
</template>
