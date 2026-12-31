import { syncFailureText } from '@/lib/syncReason'

type Translate = (key: string, values?: Record<string, unknown>) => string
type HasKey = (key: string) => boolean

export type ActivityNote = {
  count?: number
  conclusion?: string
  comment?: string
  status?: string
  phase?: string
  reason?: string
  ok?: boolean
}

/** "完成了 REQ-012/T3". Unknown actions stay as a sentence, never a message key. */
export function activityPhrase(
  action: string,
  label: string,
  t: Translate,
  te: HasKey,
  note?: ActivityNote | null,
): string {
  const base = `activity.verbs.${action.replaceAll('.', '_')}`
  const phaseName = phaseText(note?.phase, t, te)
  const values = {
    label: shownLabel(action, label, t, te),
    count: note?.count ?? 0,
    comment: note?.comment ?? '',
    phase: phaseName,
    reason: note?.reason ?? '',
  }
  if (action === 'review.voted' && note?.conclusion) {
    const specific = note.comment
      ? `${base}_${note.conclusion}`
      : `${base}_${note.conclusion}_plain`
    if (te(specific)) return t(specific, values)
  }
  if (action === 'review.concluded' && note?.status) {
    const specific = `${base}_${note.status}`
    if (te(specific)) return t(specific, values)
  }
  if (action === 'phase.skipped') {
    if (note?.reason && te(base)) return t(base, values)
    if (phaseName && te(`${base}_phase`)) return t(`${base}_phase`, values)
    if (te(`${base}_only`)) return t(`${base}_only`, values)
  }
  if ((action === 'task.cancelled' || action === 'bug.closed') && note?.reason && te(base)) {
    return `${t(base, values)} · ${note.reason}`
  }
  if (action === 'requirement.moved' && note?.reason && te(base)) {
    return `${t(base, values)}。${note.reason}`
  }
  if (action === 'repo.synced' && note?.ok === false) {
    const sentence = syncFailureText(note.reason, '', t, te)
    if (sentence) {
      return t('activity.verbs.repo_synced_failed', { label: values.label, reason: sentence })
    }
    return t('activity.verbs.repo_synced_plain', { label: values.label })
  }
  if (te(base)) return t(base, values)
  if (label) return t('activity.verbs.fallback', { label })
  return t('activity.verbs.plain')
}

function phaseText(phase: string | undefined, t: Translate, te: HasKey) {
  if (!phase) return ''
  const key = `phase.${phase}`
  return te(key) ? String(t(key)) : phase
}

function named(t: Translate, te: HasKey, key: string, fallback: string) {
  return te(key) ? String(t(key)) : fallback
}

/** Turn stored keys into the words on screen. Old rows are translated here too. */
function shownLabel(action: string, label: string, t: Translate, te: HasKey) {
  if (action === 'phase_config.updated') return named(t, te, `phase.${label}`, label)
  if (action === 'project.status_changed') return named(t, te, `projects.status_${label}`, label)
  if (action === 'setting.updated') return named(t, te, `admin-settings.${label}`, label)
  if (action === 'member.updated') return named(t, te, `role.${label}`, label)
  if (action === 'master_doc.submitted') {
    const match = /^(requirements|prototype|design|test_plan) v(\d+)$/.exec(label)
    if (!match) return label
    return `${named(t, te, `master-docs.kind.${match[1]}`, match[1] ?? label)} v${match[2]}`
  }
  return label
}
