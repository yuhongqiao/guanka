/** Date and clock, YYYY-MM-DD HH:mm, in local time. A value without a time stays a date. */
export function showDateTime(value: string | undefined): string {
  if (!value) return ''
  if (!value.includes('T')) return value.slice(0, 10)
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value.slice(0, 16).replace('T', ' ')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

/** Calendar date, YYYY-MM-DD. A value without a time stays as written. A timestamp uses the local calendar. */
export function showDate(value: string | undefined): string {
  if (!value) return ''
  if (!value.includes('T')) return value.slice(0, 10)
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value.slice(0, 10)
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

/** Month-day as the plan writes it: 12-11, 1-05. A value that is not YYYY-MM-DD stays as written. */
export function planDay(value: string): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) return value
  return `${Number(match[2])}-${match[3]}`
}

/** Month and day, MM-DD. A date with no time is sliced. A timestamp uses the local calendar. */
export function showMonthDay(value: string | undefined): string {
  if (!value) return ''
  if (!value.includes('T')) return value.slice(5, 10)
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value.slice(5, 10)
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function pad(value: number) {
  return String(value).padStart(2, '0')
}

function sameDay(left: Date, right: Date) {
  return (
    left.getFullYear() === right.getFullYear() &&
    left.getMonth() === right.getMonth() &&
    left.getDate() === right.getDate()
  )
}

/**
 * Today shows the clock time, yesterday shows the given word, and earlier days show YYYY-MM-DD.
 * A value without a time stays as the date that was written.
 */
export function showWhen(value: string | undefined, now = new Date(), yesterday = ''): string {
  if (!value) return ''
  if (!value.includes('T')) return value.slice(0, 10)
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value.slice(0, 16).replace('T', ' ')
  if (sameDay(date, now)) return `${pad(date.getHours())}:${pad(date.getMinutes())}`
  const previous = new Date(now)
  previous.setDate(previous.getDate() - 1)
  if (sameDay(date, previous)) return yesterday
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}
