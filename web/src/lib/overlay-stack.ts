import { onUnmounted, ref, watch, type WatchSource } from 'vue'

/** First layer matches --z-overlay. A new layer is one above the current top.
 *  The count starts again after the last layer closes, so a drawer that stays
 *  open does not push later confirms up toward --z-toast. */
export const OVERLAY_Z_BASE = 40
export const OVERLAY_Z_STEP = 10

const openOrders: number[] = []

export function resetOverlayStack() {
  openOrders.length = 0
}

export function claimOverlayOrder(): number {
  const order = (openOrders.at(-1) ?? 0) + 1
  openOrders.push(order)
  return order
}

export function releaseOverlayOrder(order: number) {
  const index = openOrders.indexOf(order)
  if (index >= 0) openOrders.splice(index, 1)
}

export function overlayZIndex(order: number): number {
  return OVERLAY_Z_BASE + (order - 1) * OVERLAY_Z_STEP
}

export function topOverlayOrder(): number {
  return openOrders.at(-1) ?? 0
}

/** Close this mask only. The event must not reach the layer underneath. */
export function onOverlayMaskPointerDown(event: PointerEvent, close: () => void) {
  if (event.button !== 0) return
  event.stopPropagation()
  close()
}

export function useOverlayLayer(open: WatchSource<boolean>) {
  const order = ref(0)
  const mark = ref(0)
  const zIndex = ref(OVERLAY_Z_BASE)

  function release() {
    if (order.value === 0) return
    releaseOverlayOrder(order.value)
    order.value = 0
  }

  watch(
    open,
    (value) => {
      if (value) {
        if (order.value !== 0) return
        const claimed = claimOverlayOrder()
        order.value = claimed
        mark.value = claimed
        zIndex.value = overlayZIndex(claimed)
        return
      }
      release()
    },
    { flush: 'sync', immediate: true },
  )

  onUnmounted(release)

  function isTop() {
    return order.value !== 0 && order.value === topOverlayOrder()
  }

  function guardOutside(event: Event) {
    if (!isTop()) event.preventDefault()
  }

  return { mark, zIndex, guardOutside, isTop }
}
