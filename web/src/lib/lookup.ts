// Turns a code typed in the top bar into a path in the current project.
// BUG, case and run codes are resolved by the server in REQ-011/T2.
export function lookupPath(project: string, text: string): string | null {
  const req = text.trim().match(/^(REQ-\d+)(?:\/(T\d+))?$/i)
  if (!project || !req) return null
  const code = req[1]?.toUpperCase() ?? ''
  const task = req[2]?.toUpperCase()
  const path = `/projects/${project}/requirements/${code}`
  return task ? `${path}?task=${task}` : path
}
