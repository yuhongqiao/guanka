export const PHASES = [
  'requirement',
  'prototype',
  'design',
  'development',
  'testing',
  'release',
] as const

export type PhaseKey = (typeof PHASES)[number]

export function canWork(role: string | undefined): boolean {
  return role === 'manager' || role === 'developer' || role === 'tester'
}

/** Project manager, developer, tester, and business can edit an online document. Guests cannot. */
export function canEditDoc(role: string | undefined): boolean {
  return canWork(role) || role === 'business'
}

/** The same people can upload an attachment. Guests cannot. */
export function canAttach(role: string | undefined): boolean {
  return canEditDoc(role)
}
