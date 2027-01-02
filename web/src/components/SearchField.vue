<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import Input from '@/components/ui/input.vue'
import { searchWaitMs } from '@/lib/list-query'

const props = withDefaults(
  defineProps<{
    modelValue?: string
    label: string
    name?: string
    testid?: string
  }>(),
  { modelValue: '', name: 'q', testid: undefined },
)
const emit = defineEmits<{ search: [string] }>()

const draft = ref(props.modelValue)
let timer: ReturnType<typeof setTimeout> | undefined

watch(
  () => props.modelValue,
  (value) => {
    if (value === draft.value) return
    if (timer && value !== '') return
    clearTimer()
    draft.value = value
  },
)

function clearTimer() {
  if (!timer) return
  clearTimeout(timer)
  timer = undefined
}

function commit(value: string) {
  clearTimer()
  emit('search', value)
}

function onInput(value: string) {
  draft.value = value
  clearTimer()
  if (value === '') {
    commit('')
    return
  }
  timer = setTimeout(() => {
    timer = undefined
    emit('search', draft.value)
  }, searchWaitMs)
}

onBeforeUnmount(clearTimer)
</script>

<template>
  <Input
    class="search-field"
    :model-value="draft"
    type="search"
    :name="name"
    :placeholder="label"
    :aria-label="label"
    :data-testid="testid"
    @update:model-value="onInput(String($event ?? ''))"
    @keydown.enter.prevent="commit(draft)"
  />
</template>
