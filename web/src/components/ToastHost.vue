<script setup lang="ts">
import { CircleCheck } from '@lucide/vue'
import { onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import PassStamp from '@/components/PassStamp.vue'
import { clearToasts, toasts, undoToast } from '@/lib/toast'

const { t } = useI18n()
onUnmounted(clearToasts)
</script>

<template>
  <TransitionGroup tag="div" name="toast" class="toast-stack">
    <div v-for="item in toasts" :key="item.id" class="toast" role="status">
      <PassStamp v-if="item.stamp" play />
      <CircleCheck v-else class="shrink-0 text-success" :size="17" aria-hidden="true" />
      <span>{{ item.text }}</span>
      <button v-if="item.undo" type="button" class="toast-undo" @click="undoToast(item.id)">
        {{ t('actions.undo') }}
      </button>
    </div>
  </TransitionGroup>
</template>
