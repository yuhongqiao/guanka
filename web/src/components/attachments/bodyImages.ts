import type { components } from '@/api/schema'

export const imageTypes = ['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/avif']
export type Attachment = components['schemas']['Attachment']

// A new requirement has no attachment IDs until after registration. Keep a stable
// Markdown fragment in the body and carry its random key in the uploaded filename.
const prefix = /^(img-[a-f0-9]{24})-/

export function imageKey() {
  const bytes = crypto.getRandomValues(new Uint8Array(12))
  return '#img-' + Array.from(bytes, (n) => n.toString(16).padStart(2, '0')).join('')
}

export function displayName(name: string) {
  return name.replace(prefix, '')
}

export function uploadImage(key: string, file: File) {
  const name = Array.from(file.name).slice(-165).join('')
  return new File([file], key.slice(1) + '-' + name, { type: file.type })
}

export function savedImages(project: string, files: Attachment[] = []) {
  const result = new Map<string, string>()
  for (const file of files) {
    if (!imageTypes.includes(file.contentType)) continue
    const src = `/api/projects/${encodeURIComponent(project)}/attachments/${encodeURIComponent(file.id)}`
    // Imports link directly to the attachment. Only resolve images on this record.
    result.set(src, src)
    const match = prefix.exec(file.filename)
    if (!match) continue
    const key = '#' + match[1]
    if (!result.has(key)) result.set(key, src)
  }
  return result
}
