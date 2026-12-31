// Send refresh signals only. Each tab loads its own authorized inbox.
export function listen(signal: (value: string) => void) {
  let source: EventSource
  let retry: ReturnType<typeof setTimeout>
  function connect() {
    source = new EventSource('/api/notifications/events')
    source.onmessage = (event) => signal(event.data)
    source.onerror = () => {
      signal('offline')
      if (source.readyState === EventSource.CLOSED) retry = setTimeout(connect, 15000)
    }
  }
  connect()
  return () => {
    clearTimeout(retry)
    source.close()
  }
}
