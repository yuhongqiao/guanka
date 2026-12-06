import { nextTick, onMounted, onUnmounted, ref, watch, type WatchSource } from 'vue'

export const SKELETON_DELAY = 300

export function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

export function useReducedMotion() {
  const reduced = ref(prefersReducedMotion())
  let media: MediaQueryList | null = null
  const sync = () => {
    reduced.value = media?.matches ?? false
  }
  onMounted(() => {
    if (typeof window.matchMedia !== 'function') return
    media = window.matchMedia('(prefers-reduced-motion: reduce)')
    reduced.value = media.matches
    media.addEventListener('change', sync)
  })
  onUnmounted(() => media?.removeEventListener('change', sync))
  return reduced
}

const fillable =
  '.overlay-body input:not([disabled]):not([readonly]):not([type="hidden"]):not([type="button"]):not([type="submit"]):not([type="checkbox"]):not([type="radio"]), .overlay-body textarea:not([disabled]):not([readonly]), .overlay-body select:not([disabled])'

function topOverlayPanel(): Element | null {
  let best: Element | null = null
  let bestOrder = -1
  for (const node of document.querySelectorAll('[data-overlay]')) {
    const order = Number(node.getAttribute('data-overlay-order') ?? 0)
    if (order >= bestOrder) {
      best = node
      bestOrder = order
    }
  }
  return best
}

/** Move focus into the topmost open layer: a field, the primary button, or Close. */
export function focusOpenOverlay(panel: Element | null | undefined) {
  if (!panel) return
  if (panel.getAttribute('data-layer') === 'confirm') {
    panel.querySelector<HTMLElement>('[data-testid="confirm-cancel"]')?.focus()
    return
  }
  const field = panel.querySelector<HTMLElement>(fillable)
  if (field) {
    field.focus()
    return
  }
  const primary =
    panel.querySelector<HTMLElement>('.overlay-foot button.bg-primary:not([disabled])') ??
    panel.querySelector<HTMLElement>('.overlay-foot button.bg-danger:not([disabled])')
  if (primary) {
    primary.focus()
    return
  }
  panel.querySelector<HTMLElement>('.icon-close')?.focus()
}

/** Remember the control that opened a layer, move focus in, and restore it on close. */
export function useOverlayFocus(open: WatchSource<boolean>) {
  let opener: HTMLElement | null = null
  watch(
    open,
    (value) => {
      if (value) {
        opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
      }
    },
    { flush: 'sync' },
  )
  watch(
    open,
    async (value) => {
      await nextTick()
      if (value) {
        focusOpenOverlay(topOverlayPanel())
        return
      }
      const back = opener
      opener = null
      back?.focus()
    },
    { flush: 'post' },
  )
}
