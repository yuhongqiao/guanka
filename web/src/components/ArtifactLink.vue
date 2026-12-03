<script setup lang="ts">
import { computed } from 'vue'
import { safeHref } from '@/lib/href'

const props = defineProps<{ href: string }>()

const link = computed(() => safeHref(props.href))

// A long address shows the host and the last two path parts, matching
// git.example.com/…/pull/42. The title keeps the full address.
function shorten(href: string): string {
  if ([...href].length <= 48) return href
  let url: URL
  try {
    url = new URL(href)
  } catch {
    return href
  }
  const parts = url.pathname.split('/').filter(Boolean)
  if (parts.length >= 2) return `${url.host}/…/${parts.slice(-2).join('/')}`
  if (parts.length === 1) return `${url.host}/…/${parts[0]}`
  return url.host
}

const text = computed(() => (link.value ? shorten(link.value) : props.href))
</script>

<template>
  <a v-if="link" :href="link" target="_blank" rel="noopener noreferrer" :title="href">{{ text }}</a>
  <span v-else>{{ href }}</span>
</template>
