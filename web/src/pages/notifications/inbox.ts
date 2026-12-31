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
    onSuccess: () => client.invalidateQueries({ queryKey: ['notifications'] }),
  })
  function visit(item: Notice) {
    if (!item.read) mark.mutate(item.id)
    void router.push(item.link)
  }
  return { mark, visit }
}
