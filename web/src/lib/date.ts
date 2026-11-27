export function showDate(value: string | undefined): string {
  if (!value) return ''
  return value.slice(0, 10)
}
