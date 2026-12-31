import type { components } from '@/api/schema'

export type Team = components['schemas']['TeamInput']
export type Member = components['schemas']['Member']
export const slots = ['productId', 'developerId', 'testerId'] as const
export const labels = {
  productId: 'requirements.product',
  developerId: 'requirements.developer',
  testerId: 'requirements.tester',
}

export function candidates(people: Member[], slot: keyof Team) {
  const roles = slot === 'productId' ? ['product', 'manager'] : ['developer', 'tester', 'manager']
  return people.filter(
    (m) => m.kind === 'human' && m.status === 'active' && m.userId && roles.includes(m.role),
  )
}

export function initialTeam(
  row: Team,
  people: Member[],
  me: string | undefined,
  suggest: boolean,
): Team {
  const team: Team = {}
  for (const slot of slots) {
    const options = candidates(people, slot)
    const matching = options.filter((m) => m.role + 'Id' === slot)
    const current = options.find((m) => m.userId === row[slot])
    const mine =
      slot === 'developerId'
        ? options.find((m) => m.userId === me && m.role === 'developer')
        : undefined
    const suggested =
      mine ?? (matching.length === 1 ? matching[0] : options.length === 1 ? options[0] : undefined)
    team[slot] = current?.userId ?? (suggest ? suggested?.userId : undefined) ?? ''
  }
  return team
}
