export const PHASES = [
  'requirement',
  'prototype',
  'design',
  'development',
  'testing',
  'release',
] as const

export type PhaseKey = (typeof PHASES)[number]

/** A paused or closed project is read-only. A missing status still counts as open, so buttons stay until the project loads. */
export function projectWritable(status: string | undefined): boolean {
  return status !== 'paused' && status !== 'closed'
}

export function canWork(role: string | undefined): boolean {
  return role === 'manager' || role === 'developer' || role === 'tester'
}

export function canPlanRequirements(role: string | undefined): boolean {
  return canWork(role) || role === 'product'
}

/** Project manager, developer, tester, product and business can edit an online document. Guests cannot. */
export function canEditDoc(role: string | undefined): boolean {
  return canPlanRequirements(role) || role === 'business'
}

/** The same people can upload an attachment. Guests cannot. */
export function canAttach(role: string | undefined): boolean {
  return canEditDoc(role)
}

/** Reporting is open to project workers and business reviewers, not guests. */
export function canReportBug(role: string | undefined): boolean {
  return canPlanRequirements(role) || role === 'business'
}
