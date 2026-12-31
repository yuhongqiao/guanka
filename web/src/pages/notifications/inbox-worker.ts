import { listen } from './stream'

// One connection per signed-in user, even on HTTP/1.1's small per-origin budget.
const tabs = new Set<MessagePort>()
let stop: (() => void) | undefined
let state = ''

self.addEventListener('connect', (event) => {
  if (!(event instanceof MessageEvent)) return
  const port = event.ports[0]
  if (!port) return
  tabs.add(port)
  if (state) port.postMessage(state)
  stop ??= listen((value) => {
    state = value === 'offline' ? value : 'ready'
    for (const tab of tabs) tab.postMessage(value)
  })
  port.onmessage = () => {
    tabs.delete(port)
    port.close()
    if (!tabs.size) {
      stop?.()
      stop = undefined
      state = ''
    }
  }
})
