import { ApiError } from '@/api/client'

type Translate = (key: string, values?: Record<string, unknown>) => string

export function errorText(t: Translate, err: unknown): string {
  if (err instanceof ApiError) {
    const key = `errors.${err.code}`
    const text = t(key, { code: err.code, codes: err.message, reason: err.message })
    return text === key ? t('errors.UNKNOWN', { code: err.code }) : text
  }
  return t('errors.UNKNOWN', { code: 'UNKNOWN' })
}

export function fieldMessage(t: Translate, err: unknown, location: string): string {
  if (!(err instanceof ApiError)) return ''
  return err.details.some((item) => item.location === location) ? t('states.invalid') : ''
}
