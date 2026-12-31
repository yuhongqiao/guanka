<script setup lang="ts">
import { Bell, X } from '@lucide/vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { inbox, useInboxActions, type Notice } from './inbox'

const NotificationList = defineAsyncComponent(() => import('./NotificationList.vue'))
const props = defineProps<{ user: string; open: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const route = useRoute()
const client = useQueryClient()
const { visit } = useInboxActions()
const { data, refetch, isError } = useQuery({
  queryKey: ['notifications', 'latest', props.user],
  queryFn: () => inbox(true, 1),
  retry: false,
  gcTime: 0,
})
const count = computed(() => data.value?.unread ?? 0)
const label = computed(() =>
  count.value
    ? t('nav.bell') + ' · ' + t('notifications.count', { count: count.value })
    : t('nav.bell'),
)
const preview = ref<Notice>()
const disconnected = ref(false)
let stream: EventSource | undefined
let timer: ReturnType<typeof setTimeout>
let refreshTimer: ReturnType<typeof setTimeout>
let arrived = false
let lastShown = ''

function dismiss() {
  clearTimeout(timer)
  preview.value = undefined
}
function follow(item: Notice) {
  visit(item)
  dismiss()
}
watch(
  () => props.open,
  (open) => {
    if (open) {
      dismiss()
      void refetch()
    }
  },
)
watch(data, (value) => {
  if (preview.value?.id !== value?.items?.[0]?.id) dismiss()
})
async function refresh() {
  const show = arrived
  arrived = false
  await client.invalidateQueries({ queryKey: ['notifications'] })
  const item = data.value?.items[0]
  if (
    !show ||
    !item ||
    isError.value ||
    props.open ||
    route.name === 'notifications' ||
    lastShown === item.id
  )
    return
  lastShown = item.id
  dismiss()
  preview.value = item
  timer = setTimeout(dismiss, 6500)
}
onMounted(() => {
  if (typeof EventSource === 'undefined') return
  stream = new EventSource('/api/notifications/events')
  stream.onmessage = ({ data }) => {
    disconnected.value = false
    arrived ||= data === 'new'
    clearTimeout(refreshTimer)
    refreshTimer = setTimeout(refresh, 100)
  }
  stream.onerror = () => {
    disconnected.value = true
    if (stream?.readyState === EventSource.CLOSED) void refetch()
  }
})
onUnmounted(() => {
  stream?.close()
  clearTimeout(refreshTimer)
  dismiss()
})
</script>

<template>
  <summary
    class="icon-button relative cursor-pointer"
    role="button"
    :aria-label="label"
    :title="label"
    :aria-expanded="open"
  >
    <Bell :size="18" aria-hidden="true" :class="{ 'text-primary': open }" />
    <span v-if="count" class="badge-count" aria-hidden="true">{{
      count > 99 ? '99+' : count
    }}</span>
  </summary>
  <div v-if="open" class="menu-panel inbox-menu right-0" @keydown.esc="emit('close')">
    <p v-if="disconnected" role="status" class="px-4 pt-2 text-xs text-muted">
      {{ t('notifications.offline') }}
    </p>
    <NotificationList compact @close="emit('close')" />
  </div>
  <Teleport to="body">
    <div
      v-if="preview"
      role="status"
      class="notice flex items-start gap-3 rounded-lg border border-line bg-white p-4 text-sm"
    >
      <Bell :size="18" class="mt-0.5 shrink-0 text-primary" />
      <a
        class="grid min-w-0 flex-1 gap-1 hover:text-primary"
        :href="preview.link"
        @click.exact.prevent="follow(preview)"
      >
        <strong class="font-medium">{{ t(`notifications.${preview.event}`) }}</strong>
        <span class="line-clamp-2 break-words">{{ preview.title }}</span>
        <span class="truncate text-xs text-muted">{{ preview.project }}</span>
      </a>
      <button
        type="button"
        class="text-muted hover:text-ink"
        :title="t('actions.close')"
        :aria-label="t('actions.close')"
        @click="dismiss"
      >
        <X :size="16" />
      </button>
    </div>
  </Teleport>
</template>

<style scoped>
.inbox-menu {
  width: 432px;
  max-height: none;
  padding: 0;
  overflow: hidden;
}
.badge-count {
  position: absolute;
  top: -3px;
  right: -6px;
  min-width: 18px;
  border: 1.5px solid white;
  border-radius: 10px;
  background: #dc303a;
  padding: 0 4px;
  color: white;
  font: 600 11px/16px system-ui;
  text-align: center;
}
.notice {
  position: fixed;
  right: 22px;
  top: 66px;
  z-index: var(--z-toast);
  width: 360px;
  box-shadow: var(--shadow-pop);
}
</style>
