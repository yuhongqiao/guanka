// Only http(s) URLs may become an href. Anything else, including javascript:, is not a link.
export function safeHref(value: string): string {
  return /^https?:\/\//i.test(value) ? value : ''
}
