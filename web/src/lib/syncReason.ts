type Translate = (key: string) => string
type HasKey = (key: string) => boolean

/** The sentence for a failed sync. Old rows have no category and stay "failed". */
export function syncFailureText(
  reason: string | undefined,
  failed: string,
  t: Translate,
  te: HasKey,
): string {
  const key = `syncReason.${reason ?? ''}`
  if (reason && te(key)) return t(key)
  return failed
}
