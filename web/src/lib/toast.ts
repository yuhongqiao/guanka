import { ref } from 'vue'

export const TOAST_MS = 2500
export const UNDO_MS = 5000

export type ToastAction = () => void | Promise<void>

export type ToastItem = {
  id: number
  text: string
  undo?: ToastAction
  stamp: boolean
}

export const toasts = ref<ToastItem[]>([])

let seq = 0
const timers = new Map<number, number>()

export function dismiss(id: number) {
  const timer = timers.get(id)
  if (timer !== undefined) {
    window.clearTimeout(timer)
    timers.delete(id)
  }
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

export function clearToasts() {
  for (const id of [...timers.keys()]) dismiss(id)
  toasts.value = []
}

export function notify(text: string, options?: { undo?: ToastAction; stamp?: boolean }) {
  const id = ++seq
  const undo = options?.undo
  toasts.value = [...toasts.value, { id, text, undo, stamp: options?.stamp === true }]
  timers.set(
    id,
    window.setTimeout(() => dismiss(id), undo ? UNDO_MS : TOAST_MS),
  )
  return id
}

export async function undoToast(id: number) {
  const item = toasts.value.find((toast) => toast.id === id)
  if (!item?.undo) return false
  const run = item.undo
  dismiss(id)
  await run()
  return true
}

/** Undo for 5 seconds. `commit` runs when the window ends; Undo skips it and runs `restore`. */
export function defer(text: string, options: { commit: ToastAction; restore?: ToastAction }) {
  let undone = false
  const id = notify(text, {
    undo: () => {
      undone = true
      return options.restore?.()
    },
  })
  window.setTimeout(() => {
    if (!undone) void options.commit()
  }, UNDO_MS)
  return id
}
