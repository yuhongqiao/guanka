/** The name on the login page, the top bar, and the browser tab. */
export function productName(systemName: string | null | undefined, fallback: string): string {
  const trimmed = systemName?.trim() ?? ''
  return trimmed === '' ? fallback : trimmed
}
