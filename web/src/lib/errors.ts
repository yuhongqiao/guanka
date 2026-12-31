import { ApiError } from '@/api/client'

type Translate = (key: string, values?: Record<string, unknown>) => string

const detailKeys: Record<string, string> = {
  'the current password is wrong': 'errors.passwordWrong',
  'enter the current password': 'errors.passwordMissing',
  'use at least 8 characters': 'errors.passwordShort',
  'enter a name': 'errors.nameMissing',
  'enter a username or email address': 'account.either',
  'invalid username': 'account.usernameHint',
}

function detailText(t: Translate, message: string | undefined) {
  if (!message) return ''
  const key = detailKeys[message]
  if (!key) return ''
  const text = t(key)
  return text === key ? '' : text
}

export function errorText(t: Translate, err: unknown): string {
  if (err instanceof ApiError) {
    const values: Record<string, unknown> = {
      code: err.code,
      codes: err.message,
      reason: err.message,
    }
    if (err.code === 'ASSIGNEE_CANNOT_WORK') {
      const name = detailValue(err, 'name')
      const role = detailValue(err, 'role')
      const phase = detailValue(err, 'phase')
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

function detailValue(err: ApiError, location: string) {
  return err.details.find((item) => item.location === location)?.message ?? ''
}

export function fieldMessage(t: Translate, err: unknown, location: string): string {
  if (!(err instanceof ApiError)) return ''
  return err.details.some((item) => item.location === location) ? t('states.invalid') : ''
}

/** The sentence under one field. A known server reason is translated; anything else stays generic. */
export function fieldReason(t: Translate, err: unknown, location: string): string {
  if (!(err instanceof ApiError)) return ''
  const item = err.details.find((detail) => detail.location === location)
  if (!item) return ''
  return detailText(t, item.message) || t('states.invalid')
}

/**
 * Validation copy for a form that does not mark fields.
 * Other error codes stay on errorText, which still says to check the highlighted fields.
 */
export function plainError(t: Translate, err: unknown): string {
  if (err instanceof ApiError && err.code === 'VALIDATION_FAILED') {
    const lines: string[] = []
    for (const item of err.details) {
      const text = detailText(t, item.message)
      if (text && !lines.includes(text)) lines.push(text)
    }
    if (lines.length > 0) {
      const sep = t('errors.detailSep')
      return lines.join(sep === 'errors.detailSep' ? ' ' : sep)
    }
    return t('errors.VALIDATION_PLAIN')
  }
  return errorText(t, err)
}

const scopeReasons = ['task_unfinished', 'phase_not_in_progress', 'mixed_version'] as const

export type ReviewFailureView = {
  text: string
  linkLabel: string
  linkTo: string
}

function phaseName(t: Translate, phase: string) {
  const key = `phase.${phase}`
  const text = t(key)
  return text === key ? phase : text
}

/** A project the caller can manage. Missing allowedActions falls back to the project-manager role. */
export function canManageProject(project?: { allowedActions?: string[]; myRole?: string } | null) {
  const actions = project?.allowedActions
  if (actions) return actions.includes('edit')
  return project?.myRole === 'manager'
}

export function noApproverView(
  t: Translate,
  opts: { phase: string; canManage: boolean; project: string },
): ReviewFailureView {
  const text = t('errors.NO_APPROVER', { phase: phaseName(t, opts.phase) })
  if (opts.canManage) {
    return {
      text,
      linkLabel: t('errors.NO_APPROVER_LINK'),
      linkTo: `/projects/${opts.project}/settings?tab=phases`,
    }
  }
  const ask = t('errors.NO_APPROVER_ASK')
  const gap = text.endsWith('.') ? ' ' : ''
  return { text: `${text}${gap}${ask}`, linkLabel: '', linkTo: '' }
}

/** Review-request failures. Other errors use plainError. null means this is not an API error. */
export function reviewFailure(
  t: Translate,
  err: unknown,
  opts: { phase: string; canManage: boolean; project: string; locale: string },
): ReviewFailureView | null {
  if (!(err instanceof ApiError)) return null
  if (err.code === 'NO_APPROVER') return noApproverView(t, opts)
  if (err.code !== 'REVIEW_SCOPE_NOT_READY') {
    return { text: plainError(t, err), linkLabel: '', linkTo: '' }
  }
  const sep = opts.locale === 'en' ? ', ' : '、'
  const phase = phaseName(t, opts.phase)
  const sentences: string[] = []
  for (const reason of scopeReasons) {
    const codes = err.details
      .filter((item) => item.message === reason && item.location)
      .map((item) => item.location)
    if (codes.length === 0) continue
    sentences.push(t(`errors.scope_${reason}`, { codes: codes.join(sep), phase }))
  }
  if (sentences.length === 0)
    return { text: t('errors.REVIEW_SCOPE_NOT_READY'), linkLabel: '', linkTo: '' }
  const joiner = opts.locale === 'en' ? '. ' : '。'
  const end = opts.locale === 'en' ? '.' : '。'
  return { text: `${sentences.join(joiner)}${end}`, linkLabel: '', linkTo: '' }
}
