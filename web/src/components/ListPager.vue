<script setup lang="ts">
import { ArrowRight, ChevronLeft, ChevronRight } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { pageNumbers, pagerState } from '@/lib/list-query'

const props = withDefaults(
  defineProps<{
    offset: number
    total?: number | null
    pageSize?: number
    hasNext?: boolean
  }>(),
  { total: null, pageSize: 20, hasNext: undefined },
)
const emit = defineEmits<{ 'update:offset': [number, number?] }>()
const { t } = useI18n()
const bar = ref<HTMLElement>()
const target = ref('')
const state = computed(() => pagerState(props.offset, props.total, props.pageSize, props.hasNext))
const numbers = computed(() => pageNumbers(state.value.page, state.value.pages ?? 0))
const valid = computed(
  () =>
    /^\d+$/.test(target.value) &&
    Number(target.value) >= 1 &&
    Number(target.value) <= (state.value.pages ?? 0),
)

// A deletion or an old list link can put the current page past the end.
watch(
  state,
  ({ page, pages, pageSize }) => {
    target.value = ''
    if (pages != null && page > pages) emit('update:offset', (pages - 1) * pageSize)
  },
  { immediate: true },
)

function go(page: number, size = props.pageSize) {
  const offset = (page - 1) * size
  if (offset === props.offset && size === props.pageSize) return
  const section = bar.value?.parentElement
  if (section && section.getBoundingClientRect().top < 56) section.scrollIntoView?.()
  if (size === props.pageSize) emit('update:offset', offset)
  else emit('update:offset', offset, size)
}

function skip(delta: number) {
  const { page, pages } = state.value
  if (pages) go(Math.max(1, Math.min(pages, page + delta)))
}

function resize(event: Event) {
  const size = Number((event.target as HTMLSelectElement).value)
  go(Math.floor(props.offset / size) + 1, size)
}
</script>

<template>
  <nav
    v-if="state.visible"
    ref="bar"
    class="list-pager flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border bg-white px-4 py-2.5 text-sm tabular-nums text-muted"
    data-testid="list-pager"
    :aria-label="t('nav.pagination')"
  >
    <div v-if="total != null" class="mr-auto flex items-center gap-4">
      <span aria-live="polite">
        <span v-if="total && offset < total" class="mr-2 font-medium text-ink">
          <template v-if="offset + 1 === total">{{
            t('nav.singleItem', { number: total })
          }}</template>
          <template v-else>{{ offset + 1 }}–{{ Math.min(offset + pageSize, total) }}</template>
        </span>
        {{ t('nav.total', { count: total }) }}
        <span class="sr-only">{{ t('nav.page', { page: state.page, pages: state.pages }) }}</span>
      </span>
      <select
        :value="pageSize"
        :aria-label="t('nav.pageSize')"
        class="rounded-md border px-2 text-ink"
        @change="resize"
      >
        <option v-for="size in [20, 50, 100]" :key="size" :value="size">
          {{ t('nav.perPage', { size }) }}
        </option>
      </select>
    </div>
    <div v-if="state.pages !== 1" class="flex items-center gap-1">
      <button
        type="button"
        :aria-label="t('nav.prev')"
        :disabled="state.page <= 1"
        @click="go(state.page - 1)"
      >
        <ChevronLeft :size="17" /><span class="sr-only">{{ t('nav.prev') }}</span>
      </button>
      <span v-if="state.pages == null">{{ t('nav.pageOnly', { page: state.page }) }}</span>
      <template v-for="item in numbers" :key="item">
        <button
          v-if="typeof item === 'number'"
          type="button"
          :aria-label="t('nav.pageOnly', { page: item })"
          :aria-current="item === state.page ? 'page' : undefined"
          @click="go(item)"
        >
          {{ item }}
        </button>
        <button
          v-else
          type="button"
          :title="t(item === 'before' ? 'nav.backFive' : 'nav.forwardFive')"
          :aria-label="t(item === 'before' ? 'nav.backFive' : 'nav.forwardFive')"
          @click="skip(item === 'before' ? -5 : 5)"
        >
          …
        </button>
      </template>
      <button
        type="button"
        :aria-label="t('nav.next')"
        :disabled="state.last"
        @click="go(state.page + 1)"
      >
        <ChevronRight :size="17" /><span class="sr-only">{{ t('nav.next') }}</span>
      </button>
    </div>
    <form
      v-if="state.pages && state.pages > 7"
      class="flex items-center gap-2"
      @submit.prevent="valid && go(Number(target))"
    >
      <label class="flex items-center gap-2"
        >{{ t('nav.jump') }}
        <input
          v-model.trim="target"
          inputmode="numeric"
          autocomplete="off"
          class="w-20 rounded-md border text-center text-ink aria-invalid:border-danger"
          :placeholder="'1–' + state.pages"
          :aria-invalid="!!target && !valid"
        />
      </label>
      <button type="submit" :aria-label="t('nav.jump')" :disabled="!valid">
        <ArrowRight :size="16" />
      </button>
    </form>
  </nav>
</template>

<style scoped>
@media (min-width: 1024px) {
  .list-pager {
    position: sticky;
    bottom: 0;
    z-index: 5;
    box-shadow: 0 -3px 12px rgb(16 33 63 / 6%);
  }
}
button,
select,
input {
  height: 32px;
}
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 32px;
  padding-inline: 6px;
  border-radius: var(--radius-control);
  color: var(--color-ink);
}
button:disabled {
  color: var(--color-faint);
}
button:hover:not(:disabled, [aria-current]) {
  color: var(--color-primary);
  background: var(--color-primary-soft);
}
button[aria-current] {
  color: white;
  background: var(--color-primary);
  font-weight: 600;
  cursor: default;
}
</style>
