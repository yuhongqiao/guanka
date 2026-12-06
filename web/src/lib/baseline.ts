// Same order and dash rule as internal/app baselineLine. The page fills in the
// kind names for the current language; print and CSV keep the server's Chinese line.
const kinds = ['requirements', 'prototype', 'design', 'test_plan'] as const

export function baselineDocsLine(
  docs: { kind: string; version: number }[] | undefined,
  label: (kind: string) => string,
): string {
  const versions = new Map<string, number>()
  for (const doc of docs ?? []) {
    if (doc.version > 0) versions.set(doc.kind, doc.version)
  }
  return kinds
    .map((kind) => {
      const version = versions.get(kind) ?? 0
      return `${label(kind)} ${version > 0 ? `v${version}` : '—'}`
    })
    .join(' · ')
}
