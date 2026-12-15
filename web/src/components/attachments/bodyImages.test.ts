import { describe, expect, it } from 'vitest'
import { displayName, imageKey, savedImages, uploadImage, type Attachment } from './bodyImages'
import { useAttachmentQueue } from './queue'

describe('requirement images', () => {
  it('resolves the first matching image attachment only, even for duplicate filenames', () => {
    const key = imageKey()
    const file = new File(['image'], '示例.png', { type: 'image/png' })
    const { name } = uploadImage(key, file)
    expect(displayName(name)).toBe(file.name)
    const item = { filename: name, id: 'photo', contentType: file.type } as Attachment
    const other = { ...item, id: 'other' }
    expect(savedImages('demo', [item, other]).get(key)).toBe('/api/projects/demo/attachments/photo')
    expect(savedImages('demo', [{ ...item, contentType: 'text/html' }]).has(key)).toBe(false)
    expect(savedImages('demo', []).has(key)).toBe(false)
    expect(savedImages('demo', [{ ...item, filename: file.name }]).size).toBe(0)
  })

  it('stages only referenced pictures, keeps the link on replacement and clears drafts', () => {
    const queue = useAttachmentQueue()
    const photo = new File(['image'], 'shot.png', { type: 'image/png' })
    const key = imageKey()
    queue.images.set(key, photo)
    queue.images.set(imageKey(), photo)
    const body = '![](' + key + ')'
    queue.prepareImages(body + body)
    queue.prepareImages(body)
    expect(queue.files).toHaveLength(1)
    queue.replaceFailed(new File(['small'], 'other.png', { type: 'image/png' }))
    expect(queue.files[0]?.key).toBe(key)
    queue.clear()
    expect(queue.files).toHaveLength(0)
    expect(queue.images.size).toBe(0)
  })
})
