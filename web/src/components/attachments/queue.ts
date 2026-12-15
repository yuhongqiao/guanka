import { reactive, ref } from 'vue'
import { uploadAttachment } from '@/api/client'
import { uploadImage } from './bodyImages'

export function allowFileDrop(event: DragEvent) {
  if (event.dataTransfer?.types.includes('Files')) event.preventDefault()
}

export function useAttachmentQueue() {
  const files = ref<{ id: symbol; file: File; key?: string }[]>([])
  const images = reactive(new Map<string, File>())

  function prepareImages(body: string) {
    files.value = files.value.filter((item) => !item.key)
    for (const [key, file] of images) {
      if (body.includes('(' + key + ')')) files.value.push({ id: Symbol(), key, file })
    }
  }
  const total = ref(0)
  const error = ref<unknown>()

  function add(list?: FileList | null) {
    if (!list?.length || total.value) return
    for (const file of Array.from(list)) files.value.push({ id: Symbol(), file })
  }

  function take(event: ClipboardEvent | DragEvent) {
    const list = 'clipboardData' in event ? event.clipboardData?.files : event.dataTransfer?.files
    if (!list?.length || event.defaultPrevented) return false
    event.preventDefault()
    add(list)
    return true
  }

  function replaceFailed(file: File) {
    files.value[0] = { id: Symbol(), file, key: files.value[0]?.key }
    error.value = null
  }

  function remove(index: number) {
    files.value.splice(index, 1)
    if (!index) error.value = null
  }

  function clear() {
    images.clear()
    files.value = []
    error.value = null
  }

  async function upload(project: string, kind: string, id: string) {
    if (total.value) return false
    error.value = null
    total.value = files.value.length
    try {
      // Retire each successful upload immediately. Retrying cannot resend it.
      while (files.value[0]) {
        const { file, key } = files.value[0]
        await uploadAttachment(project, kind, id, key ? uploadImage(key, file) : file)
        if (key) images.delete(key)
        files.value.shift()
      }
      return true
    } catch (err) {
      error.value = err
      return false
    } finally {
      total.value = 0
    }
  }

  return reactive({
    files,
    images,
    prepareImages,
    total,
    error,
    add,
    take,
    replaceFailed,
    remove,
    clear,
    upload,
  })
}

export type AttachmentQueue = ReturnType<typeof useAttachmentQueue>
