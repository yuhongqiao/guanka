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

/** Success notice. Pages pass the sentence; the verb matches the button they clicked. */
export function succeeded(text: string) {
  const previous = toasts.value.find((item) => !item.undo && !item.stamp && item.text === text)
  if (previous) dismiss(previous.id)
  return notify(text)
}

export async function undoToast(id: number) {
  const item = toasts.value.find((toast) => toast.id === id)
  if (!item?.undo) return false
  const run = item.undo
  dismiss(id)
  await run()
  return true
}

type DeferredJob = {
  undone: boolean
  sent: boolean
  commit: (keepalive: boolean) => void
}

const jobs = new Set<DeferredJob>()

function flushDeferred() {
  for (const job of jobs) {
    if (job.undone || job.sent) continue
    job.sent = true
    job.commit(true)
  }
  jobs.clear()
}

if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', flushDeferred)
}

/** Drop deferred writes without sending them. Tests use this between cases. */
export function dropDeferred() {
  for (const job of jobs) job.undone = true
  jobs.clear()
}

/**
 * Undo for 5 seconds. `commit` runs when the window ends.
 * Closing or refreshing the page sends it immediately with keepalive, and only once.
 * Undo skips both.
 */
export function defer(
  text: string,
  options: {
    commit: (keepalive: boolean) => void | Promise<void>
    restore?: ToastAction
  },
) {
  const job: DeferredJob = {
    undone: false,
    sent: false,
    commit: (keepalive) => {
      void options.commit(keepalive)
    },
  }
  jobs.add(job)
  const id = notify(text, {
    undo: () => {
      job.undone = true
      jobs.delete(job)
      return options.restore?.()
    },
  })
  window.setTimeout(() => {
    if (job.undone || job.sent) return
    job.sent = true
    jobs.delete(job)
    void options.commit(false)
  }, UNDO_MS)
  return id
}
