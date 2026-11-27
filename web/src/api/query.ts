import { QueryClient } from '@tanstack/vue-query'
import { ApiError } from './client'

/**
 * 4xx is the caller's fault and will not change on a retry. 5xx and network
 * errors still use TanStack Query's default of three attempts.
 */
export function retryQuery(failureCount: number, error: Error): boolean {
  if (error instanceof ApiError && error.status < 500) return false
  return failureCount < 3
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: retryQuery,
      refetchOnWindowFocus: true,
    },
  },
})

export const LIST_LIMIT = 200

/** Drop every cached response for one project after a write. */
export function invalidateProject(code: string) {
  return queryClient.invalidateQueries({ queryKey: ['projects', code] })
}
