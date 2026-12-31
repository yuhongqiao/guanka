// Keep the link in versioned Markdown, separate from the document path.
export function prototypeURL(input: string) {
  const raw = input.trim()
  if (!/^https?:\/\/[^\s<>\\]+$/i.test(raw)) return ''
  try {
    const url = new URL(raw)
    return url.username || url.password ? '' : url.href
  } catch {
    return ''
  }
}

export function readPrototype(body: string) {
  const match = /^\[([^\]\n]+)\]\(<([^<>\n]+)> "prototype"\)(?:\n\n|$)/.exec(body)
  const url = prototypeURL(match?.[2] ?? '')
  return { url, label: match?.[1], notes: url && match ? body.slice(match[0].length) : body }
}

export function writePrototype(link: string, notes: string, label: string) {
  const url = prototypeURL(link)
  return url ? '[' + label + '](<' + url + '> "prototype")' + (notes ? '\n\n' + notes : '') : notes
}
