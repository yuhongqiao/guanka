<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

const props = defineProps<{
  columns: { key: string; label: string }[]
  rows: { id: string; cells: Record<string, string> }[]
  total: number
  empty?: string
}>()
const selected = defineModel<string[]>('selected', { default: () => [] })
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const pageSize = computed(() => {
  const size = Number(route.query.size) || 20
  return size === 50 || size === 100 ? size : 20
})
const sort = computed(() => String(route.query.sort ?? ''))
const dir = computed(() => (route.query.dir === 'desc' ? 'desc' : 'asc'))
const search = computed(() => String(route.query.q ?? ''))
const draft = ref(search.value)
watch(search, (value) => {
  draft.value = value
})
const pageCount = computed(() => Math.max(1, Math.ceil(props.total / pageSize.value)))

function write(next: Record<string, string | undefined>) {
  const query = { ...route.query }
  for (const [key, value] of Object.entries(next)) {
    if (value) query[key] = value
    else delete query[key]
  }
  void router.replace({ query })
}

function toggleSort(key: string) {
  if (sort.value === key) {
    write({ sort: key, dir: dir.value === 'asc' ? 'desc' : 'asc', page: '1' })
    return
  }
  write({ sort: key, dir: 'asc', page: '1' })
}

function toggleRow(id: string, on: boolean) {
  selected.value = on ? [...selected.value, id] : selected.value.filter((item) => item !== id)
}

function toggleAll(on: boolean) {
  selected.value = on ? props.rows.map((row) => row.id) : []
}
</script>

<template>
  <div>
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <input
        v-model="draft"
        class="rounded-lg border px-3 py-2 text-sm"
        type="search"
        :aria-label="t('nav.search')"
        @change="write({ q: draft, page: '1' })"
      />
      <slot name="filters" />
    </div>
    <p v-if="rows.length === 0" class="text-neutral-500">{{ empty || t('states.empty') }}</p>
    <table v-else class="w-full text-sm">
      <thead>
        <tr>
          <th class="w-8">
            <input
              type="checkbox"
              :aria-label="t('nav.selectAll')"
              :checked="selected.length === rows.length && rows.length > 0"
              @change="toggleAll(($event.target as HTMLInputElement).checked)"
            />
          </th>
          <th v-for="column in columns" :key="column.key" class="px-2 py-2 text-left">
            <button type="button" @click="toggleSort(column.key)">
              {{ column.label }}
              <span v-if="sort === column.key">{{ dir === 'asc' ? '↑' : '↓' }}</span>
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id">
          <td>
            <input
              type="checkbox"
              :aria-label="row.id"
              :checked="selected.includes(row.id)"
              @change="toggleRow(row.id, ($event.target as HTMLInputElement).checked)"
            />
          </td>
          <td v-for="column in columns" :key="column.key" class="px-2 py-2">
            {{ row.cells[column.key] }}
          </td>
        </tr>
      </tbody>
    </table>
    <div class="mt-3 flex items-center gap-3 text-sm">
      <span>{{ t('nav.total', { count: total }) }}</span>
      <button type="button" :disabled="page <= 1" @click="write({ page: String(page - 1) })">
        ‹
      </button>
      <span>{{ page }} / {{ pageCount }}</span>
      <button
        type="button"
        :disabled="page >= pageCount"
        @click="write({ page: String(page + 1) })"
      >
        ›
      </button>
      <select
        :aria-label="t('nav.pageSize')"
        :value="String(pageSize)"
        @change="write({ size: ($event.target as HTMLSelectElement).value, page: '1' })"
      >
        <option value="20">20</option>
        <option value="50">50</option>
        <option value="100">100</option>
      </select>
    </div>
  </div>
</template>
