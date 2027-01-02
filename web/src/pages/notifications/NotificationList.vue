<script setup lang="ts">
import { vTabRail } from '@/lib/motion'
import {
  Bell,
  Bug,
  CheckCheck,
  Check,
  ClipboardCheck,
  ListChecks,
  MessageSquare,
  FileText,
  CircleAlert,
  ChevronLeft,
  ChevronRight,
} from '@lucide/vue'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { inbox, useInboxActions, type Notice } from './inbox'

const props = defineProps<{ compact?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const { mark, visit } = useInboxActions()
const route = useRoute()
const router = useRouter()
const compactUnread = ref(false)
const unread = computed(() => (props.compact ? compactUnread.value : route.query.unread === '1'))
const page = computed(() => {
  const n = Number(route.query.page)
  return !props.compact && Number.isInteger(n) && n > 0 && n <= 100000000 ? n : 1
})
const size = props.compact ? 6 : 20
const { data, isPending, isError, refetch } = useQuery({
  queryKey: computed(() => ['notifications', 'list', unread.value, size, page.value]),
  queryFn: () => inbox(unread.value, size, (page.value - 1) * size),
  retry: false,
  gcTime: 0,
})
watch(data, (value) => {
  if (value && !value.items.length && page.value > 1) go(1, unread.value, true)
})
const dateFormat = computed(
  () =>
    new Intl.DateTimeFormat(locale.value, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }),
)
function icon(event: string) {
  switch (event.split('.')[0]) {
    case 'bug':
      return Bug
    case 'requirement':
      return FileText
    case 'task':
      return ListChecks
    case 'review':
      return ClipboardCheck
    case 'comment':
      return MessageSquare
    case 'blocker':
      return CircleAlert
    default:
      return Bell
  }
}
async function open(item: Notice) {
  if (await visit(item)) emit('close')
}
function go(next: number, onlyUnread = unread.value, replace = false) {
  if (props.compact) {
    compactUnread.value = onlyUnread
    return
  }
  void router.push({
    query: { unread: onlyUnread ? '1' : undefined, page: next > 1 ? next : undefined },
    replace,
  })
}
</script>

<template>
  <section
    class="inbox text-sm text-ink"
    :class="compact ? 'compact' : 'mx-auto max-w-4xl rounded-lg border border-line bg-white'"
    :aria-label="t('notifications.title')"
  >
    <div class="flex items-center justify-between gap-3 px-4 pt-4">
      <component :is="compact ? 'h2' : 'h1'" class="text-base font-semibold">{{
        t('notifications.title')
      }}</component>
      <button
        type="button"
        class="inline-flex items-center gap-1 text-xs text-primary disabled:text-muted"
        :disabled="!data?.unread || mark.isPending.value"
        @click="mark.mutate('all')"
      >
        <CheckCheck :size="15" />{{ t('notifications.readAll') }}
      </button>
    </div>
    <div v-tab-rail="unread" class="tab-strip flex gap-6 border-b border-line px-4">
      <button
        v-for="value in [false, true]"
        :key="String(value)"
        type="button"
        class="border-b-2 py-2.5"
        :class="
          unread === value
            ? 'border-primary font-medium text-primary'
            : 'border-transparent text-muted'
        "
        :aria-pressed="unread === value"
        @click="go(1, value)"
      >
        {{ value ? t('notifications.unread') : t('notifications.all')
        }}<span v-if="value && data?.unread" class="ml-1 text-xs">{{ data.unread }}</span>
      </button>
    </div>
    <p v-if="mark.isError.value" role="alert" class="px-4 pt-2 text-red-600">
      {{ t('notifications.readFailed') }}
    </p>
    <div class="feed min-h-0 overflow-auto">
      <p v-if="isPending" class="py-12 text-center text-muted">{{ t('states.loading') }}</p>
      <p v-else-if="isError" role="alert" class="py-12 text-center">
        {{ t('notifications.failed') }}
        <button type="button" class="text-primary" @click="refetch()">
          {{ t('actions.retry') }}
        </button>
      </p>
      <div v-else-if="!data?.items.length" class="grid justify-items-center gap-2 py-12 text-muted">
        <Bell :size="24" />{{ t(unread ? 'notifications.clear' : 'notifications.empty') }}
      </div>
      <div
        v-for="item in isError ? [] : data?.items"
        :key="item.id"
        class="row group flex items-center gap-2 border-b border-line px-4 last:border-0 hover:bg-slate-50"
        :class="{ unread: !item.read }"
      >
        <a
          :href="item.link"
          class="flex min-w-0 flex-1 items-start gap-3 py-3"
          @click.exact.prevent="open(item)"
        >
          <span
            class="symbol mt-0.5 grid size-8 shrink-0 place-items-center rounded-lg"
            :data-type="item.event.split('.')[0]"
            ><component :is="icon(item.event)" :size="17"
          /></span>
          <span class="grid min-w-0 flex-1 gap-1">
            <span class="flex items-center justify-between gap-2">
              <span :class="item.read ? 'text-muted' : 'font-medium'">{{
                t(`notifications.${item.event}`)
              }}</span>
              <time
                class="shrink-0 text-xs text-muted"
                :datetime="item.createdAt"
                :title="new Date(item.createdAt).toLocaleString(locale)"
                >{{ dateFormat.format(new Date(item.createdAt)) }}</time
              >
            </span>
            <span
              class="break-words group-hover:text-primary"
              :class="{ 'line-clamp-2': compact }"
              :title="item.title"
              >{{ item.title }}</span
            >
            <span class="truncate text-xs text-muted">{{ item.project }}</span>
          </span>
        </a>
        <div class="w-6 shrink-0">
          <button
            v-if="!item.read"
            type="button"
            class="read grid size-6 place-items-center rounded text-primary hover:bg-blue-100"
            :title="t('notifications.read')"
            :aria-label="t('notifications.read')"
            :disabled="mark.isPending.value"
            @click="mark.mutate(item.id)"
          >
            <span class="size-2 rounded-full bg-primary"></span><Check :size="16" />
          </button>
        </div>
      </div>
    </div>
    <RouterLink
      v-if="compact"
      class="block border-t border-line py-3 text-center text-primary hover:bg-slate-50"
      :to="{ path: '/notifications', query: unread ? { unread: '1' } : {} }"
      @click="emit('close')"
      >{{ t('notifications.more') }}</RouterLink
    >
    <div
      v-else-if="page > 1 || data?.more"
      class="flex items-center justify-center gap-5 border-t border-line py-2"
    >
      <button
        type="button"
        class="icon-button disabled:opacity-30"
        :title="t('notifications.previous')"
        :aria-label="t('notifications.previous')"
        :disabled="page === 1"
        @click="go(page - 1)"
      >
        <ChevronLeft />
      </button>
      {{ t('notifications.page', { page }) }}
      <button
        type="button"
        class="icon-button disabled:opacity-30"
        :title="t('notifications.next')"
        :aria-label="t('notifications.next')"
        :disabled="!data?.more"
        @click="go(page + 1)"
      >
        <ChevronRight />
      </button>
    </div>
  </section>
</template>

<style scoped>
.compact {
  display: flex;
  flex-direction: column;
  max-height: min(590px, calc(100vh - 90px));
}
.unread:not(:hover) {
  background: #f7faff;
}
.symbol {
  color: var(--color-primary);
  background: #e9f1ff;
}
.symbol[data-type='bug'],
.symbol[data-type='blocker'] {
  color: #c24137;
  background: #fff0ee;
}
.symbol[data-type='review'],
.symbol[data-type='task'] {
  color: #09765d;
  background: #def7ef;
}
.symbol[data-type='comment'] {
  color: #7652bf;
  background: #f1ebff;
}
.read svg,
.row:is(:hover, :focus-within) .read span {
  display: none;
}
.row:is(:hover, :focus-within) .read svg {
  display: block;
}
</style>
