<script setup lang="ts">
import EmptyArt from '@/components/EmptyArt.vue'
</script>

<template>
  <div class="empty-next">
    <EmptyArt />
    <div class="empty-copy">
      <slot />
    </div>
  </div>
</template>
