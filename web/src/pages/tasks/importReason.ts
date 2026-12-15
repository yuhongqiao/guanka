type Translate = (key: string, values?: Record<string, unknown>) => string

/** Turn an import preview reason into a sentence. A cycle path is shown as written. */
export function importReason(t: Translate, reason: string): string {
  const text = reason.trim()
  if (text.includes('→')) return t('tasks.reasons.cycle', { path: text })
  const closed =
    /^phase ([a-z_]+) of (?:(\S+) in )?(\S+) is ([a-z_]+) and takes no new tasks; phases that still take new tasks: (.+)$/.exec(
      text,
    )
  if (closed) {
    const phase = reasonWord(t, 'phase', closed[1] ?? '')
    const requirement = closed[2] ?? ''
    const version = closed[3] ?? ''
    const status = reasonWord(t, 'status', closed[4] ?? '')
    const open = openPhases(t, closed[5] ?? '')
    if (requirement) {
      return t('tasks.reasons.phaseClosedOf', { version, requirement, phase, status, open })
    }
    return t('tasks.reasons.phaseClosed', { version, phase, status, open })
  }
  const unknown = /^unknown predecessor (.+) in /.exec(text)
  if (unknown?.[1]) return t('tasks.reasons.unknown_predecessor', { ref: unknown[1] })
  const self = /^a task cannot depend on itself: (.+)$/.exec(text)
  if (self?.[1]) return t('tasks.reasons.self_predecessor', { ref: self[1] })
  const duplicate = /^a predecessor is listed twice: (.+)$/.exec(text)
  if (duplicate?.[1]) return t('tasks.reasons.duplicate_predecessor', { ref: duplicate[1] })
  if (text === 'bad_start' || text.startsWith('start ') || text.startsWith('a start date')) {
    return t('tasks.reasons.bad_start')
  }
  const key = `tasks.reasons.${text}`
  const specific = t(key)
  if (specific !== key) return specific
  return t('tasks.reasons.not_importable')
}

function reasonWord(t: Translate, group: 'phase' | 'status', code: string) {
  const key = `${group}.${code}`
  const value = t(key)
  return value === key ? code : value
}

function openPhases(t: Translate, list: string) {
  if (list === 'none') return t('tasks.reasons.phaseClosedNone')
  return list
    .split(', ')
    .filter((code) => code !== '')
    .map((code) => reasonWord(t, 'phase', code))
    .join(t('tasks.reasons.phaseJoin'))
}

/** The WBS code the sheet wrote, when the imported number differs. */
export function sheetCode(note: string | undefined): string {
  if (!note) return ''
  return /表里是 ([^，]+)/.exec(note)?.[1] ?? ''
}
