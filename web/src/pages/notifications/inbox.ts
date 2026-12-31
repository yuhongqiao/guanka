import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import type { components } from '@/api/schema'

export type Notice = components['schemas']['Notification']

export function inbox(unread: boolean, limit: number, offset = 0) {
  return call(api.GET('/api/notifications', { params: { query: { unread, limit, offset } } }))
}

export function useInboxActions() {
  const client = useQueryClient()
  const router = useRouter()
  const mark = useMutation({
    mutationFn: (id: string) => call(api.POST('/api/notifications/read', { body: { id } })),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['notifications'] })
    },
  })
  async function visit(item: Notice) {
    const from = router.currentRoute.value
    if (!item.read) {
      if (mark.isPending.value) return false
      try {
        await mark.mutateAsync(item.id)
      } catch {
        // The originating surface shows the mutation error and stays open for retry.
        return false
      }
    }
    if (router.currentRoute.value !== from) return false
    await router.push(item.link)
    return true
  }
  return { mark, visit }
}
