<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, call } from '@/api/client'
import SearchField from '@/components/SearchField.vue'
import Select from '@/components/ui/select.vue'

const props = defineProps<{
  project: string
  id: string
  placeholder: string
  label?: string
  version?: string
}>()
const code = defineModel<string>({ required: true })
const { t } = useI18n()
const search = ref('')
const { data, error, refetch, isPending } = useQuery({
  queryKey: computed(() => [
    'projects',
    props.project,
    'requirements',
    'picker',
    search.value,
    props.version,
  ]),
  queryFn: ({ signal }) =>
    call(
      api.GET('/api/projects/{project}/requirements', {
        params: {
          path: { project: props.project },
          query: {
            overview: true,
            q: search.value || undefined,
            version: props.version || undefined,
            limit: '20',
          },
        },
        signal,
      }),
    ),
  staleTime: 30000,
})
const items = computed(() => data.value?.items ?? [])
</script>

<template>
  <div class="min-w-0 space-y-1">
    <SearchField
      v-if="search || (data?.total ?? 0) > 20"
      :model-value="search"
      name="requirement-search"
      :label="t('requirements.search')"
      @search="search = $event.trim()"
    />
    <Select :id="id" v-model="code" :aria-label="label || t('bugs.requirement')">
      <option value="">{{ placeholder }}</option>
      <slot />
      <option
        v-if="
          code && !(code === 'none' && $slots.default) && !items.some((item) => item.code === code)
        "
        :value="code"
      >
        {{ code }}
      </option>
      <option v-for="item in items" :key="item.id" :value="item.code">
        {{ item.code }} · {{ item.name }}
      </option>
    </Select>
    <button v-if="error" type="button" class="text-xs text-danger" @click="refetch()">
      {{ t('actions.retry') }}
    </button>
    <p v-else-if="(data?.total ?? 0) > 20" class="text-xs text-muted">{{ t('bugs.narrow') }}</p>
    <p v-else-if="search && !isPending && !items.length" class="text-xs text-muted">
      {{ t('bugs.noRequirement') }}
    </p>
  </div>
</template>
