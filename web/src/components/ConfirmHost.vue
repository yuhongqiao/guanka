<script setup lang="ts">
import { AlertDialogCancel } from 'reka-ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AlertDialog from '@/components/ui/alert-dialog.vue'
import Button from '@/components/ui/button.vue'
import { confirmRequest, settleConfirm } from '@/lib/confirm'

const { t } = useI18n()
const open = computed(() => confirmRequest.value != null)
</script>

<template>
  <AlertDialog :open="open" :title="confirmRequest?.title ?? ''" @close="settleConfirm(false)">
    {{ confirmRequest?.body }}
    <template #actions>
      <AlertDialogCancel as-child>
        <Button
          variant="ghost"
          type="button"
          data-testid="confirm-cancel"
          @click="settleConfirm(false)"
        >
          {{ t('actions.cancel') }}
        </Button>
      </AlertDialogCancel>
      <Button
        type="button"
        data-testid="confirm-action"
        :variant="confirmRequest?.danger ? 'danger' : 'primary'"
        @click="settleConfirm(true)"
      >
        {{ confirmRequest?.action }}
      </Button>
    </template>
  </AlertDialog>
</template>
