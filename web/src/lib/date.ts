export function showDate(value: string | undefined): string {
  if (!value) return ''
  return value.slice(0, 10)
}

function pad(value: number) {
  return String(value).padStart(2, '0')
}

/** A timestamp shown in the viewer's local time. A date-only value stays as written. */
export function showWhen(value: string | undefined): string {
  if (!value) return ''
  if (!value.includes('T')) return value.slice(0, 16)
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value.slice(0, 16).replace('T', ' ')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}
