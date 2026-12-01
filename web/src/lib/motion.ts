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

const focusable = 'input, textarea, select, button, a[href]'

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
        const panels = document.querySelectorAll('[data-overlay]')
        const panel = panels.item(panels.length - 1)
        panel?.querySelector<HTMLElement>(focusable)?.focus()
        return
      }
      const back = opener
      opener = null
      back?.focus()
    },
    { flush: 'post' },
  )
}
