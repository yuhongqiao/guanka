type Translate = (key: string, values?: Record<string, unknown>) => string
type HasKey = (key: string) => boolean

/** "完成了 REQ-012/T3". Unknown actions stay as a sentence, never a message key. */
export function activityPhrase(action: string, label: string, t: Translate, te: HasKey): string {
  const key = `activity.verbs.${action.replaceAll('.', '_')}`
  if (te(key)) return t(key, { label })
  if (label) return t('activity.verbs.fallback', { label })
  return t('activity.verbs.plain')
}
