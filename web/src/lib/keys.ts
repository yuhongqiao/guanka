/** Esc closes the top menu. Cmd/Ctrl+Enter submits the form that has focus. */
export function onAppKey(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    if (document.querySelector('[data-overlay]')) return
    const open = [...document.querySelectorAll('details[open]')].at(-1)
    if (open instanceof HTMLDetailsElement) open.open = false
    return
  }
  if (event.key !== 'Enter' || (!event.metaKey && !event.ctrlKey)) return
  const target = event.target
  if (!(target instanceof HTMLElement)) return
  const form = target.closest('form')
  if (!(form instanceof HTMLFormElement)) return
  event.preventDefault()
  try {
    form.requestSubmit()
  } catch {
    // A disabled submit button makes requestSubmit throw. The form stays put.
  }
}
