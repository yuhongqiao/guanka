const alphabet = 'abcdefghijkmnpqrstuvwxyz23456789'

/** A password an administrator can read aloud and hand to someone. */
export function suggestPassword(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(6))
  const tail = [...bytes].map((value) => alphabet[value % alphabet.length]).join('')
  return `correct-horse-${tail}`
}
