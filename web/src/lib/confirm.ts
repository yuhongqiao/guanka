import { ref } from 'vue'

export type ConfirmOptions = {
  title: string
  body: string
  action: string
  danger?: boolean
}

type PendingConfirm = ConfirmOptions & {
  resolve: (value: boolean) => void
}

export const confirmRequest = ref<PendingConfirm | null>(null)

/** Ask with the product dialog. Resolves false on cancel, Esc, or the backdrop. */
export function confirm(options: ConfirmOptions): Promise<boolean> {
  confirmRequest.value?.resolve(false)
  return new Promise((resolve) => {
    confirmRequest.value = { ...options, danger: options.danger === true, resolve }
  })
}

export function settleConfirm(value: boolean) {
  const current = confirmRequest.value
  if (!current) return
  confirmRequest.value = null
  current.resolve(value)
}
