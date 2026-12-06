// acceptanceLines splits a requirement's acceptance text the same way as
// internal/domain StripListMarker and AcceptanceLines. Trim the left side,
// drop one leading list marker ("- ", "* ", "+ ", "1. ", "1) "), then trim.
// A blank line is not a criterion. A marker with nothing after it is not one either.

function trimLeft(line: string): string {
  let index = 0
  while (
    index < line.length &&
    (line[index] === ' ' || line[index] === '\t' || line[index] === '\r')
  ) {
    index += 1
  }
  return line.slice(index)
}

function stripListMarker(line: string): string {
  if (line.length >= 2) {
    const head = line.slice(0, 2)
    if (head === '- ' || head === '* ' || head === '+ ') return line.slice(2).trim()
  }
  let index = 0
  while (index < line.length) {
    const digit = line[index]
    if (digit === undefined || digit < '0' || digit > '9') break
    index += 1
  }
  const mark = line[index]
  const gap = line[index + 1]
  if (index > 0 && (mark === '.' || mark === ')') && gap === ' ') {
    return line.slice(index + 2).trim()
  }
  return line
}

export function acceptanceLines(text: string): string[] {
  const lines: string[] = []
  for (const raw of text.split('\n')) {
    const line = stripListMarker(trimLeft(raw)).trim()
    if (line !== '') lines.push(line)
  }
  return lines
}
