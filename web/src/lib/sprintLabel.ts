// A sprint created automatically uses its code as its name. Writing both repeats it.

export function sameSprintName(code: string, name: string) {
  return name.trim() === code.trim()
}

export function sprintCodeAndName(code: string, name: string) {
  if (sameSprintName(code, name)) return code
  const trimmed = name.trim()
  return trimmed ? `${code} ${trimmed}` : code
}

export function sprintWithVersion(version: string, code: string, name: string) {
  const head = version ? `${version} ${code}` : code
  if (sameSprintName(code, name)) return head
  const trimmed = name.trim()
  return trimmed ? `${head} ${trimmed}` : head
}
