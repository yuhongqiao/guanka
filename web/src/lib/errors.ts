import { ApiError } from '@/api/client'

type Translate = (key: string, values?: Record<string, unknown>) => string

export function errorText(t: Translate, err: unknown): string {
  if (err instanceof ApiError) {
    const values: Record<string, unknown> = {
      code: err.code,
      codes: err.message,
      reason: err.message,
    }
    if (err.code === 'ASSIGNEE_CANNOT_WORK') {
      const [name = '', role = '', phase = ''] = err.message.split('|')
      const roleKey = `role.${role}`
      const phaseKey = `phase.${phase}`
      const roleText = t(roleKey)
      const phaseText = t(phaseKey)
      values.name = name
      values.role = roleText === roleKey ? role : roleText
      values.phase = phaseText === phaseKey ? phase : phaseText
    }
    const key = `errors.${err.code}`
    const text = t(key, values)
    return text === key ? t('errors.UNKNOWN', { code: err.code }) : text
  }
  return t('errors.UNKNOWN', { code: 'UNKNOWN' })
}

export function fieldMessage(t: Translate, err: unknown, location: string): string {
  if (!(err instanceof ApiError)) return ''
  return err.details.some((item) => item.location === location) ? t('states.invalid') : ''
}
