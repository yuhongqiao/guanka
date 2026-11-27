export const PHASES = [
  'requirement',
  'prototype',
  'design',
  'development',
  'testing',
  'release',
] as const

export type PhaseKey = (typeof PHASES)[number]

const marks: Record<string, string> = {
  not_started: '⬜',
  in_progress: '🔵',
  pending_review: '🟡',
  passed: '✅',
  blocked: '🔴',
  skipped: '⚫',
  cancelled: '⚫',
}

export function statusMark(status: string): string {
  return marks[status] ?? '·'
}

export function canWork(role: string | undefined): boolean {
  return role === 'manager' || role === 'developer' || role === 'tester'
}
