import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, call } from '@/api/client'

export function useBugModules(project: () => string) {
  return useQuery({
    queryKey: computed(() => ['projects', project(), 'bug-modules']),
    staleTime: 30000,
    queryFn: ({ signal }) =>
      call(
        api.GET('/api/projects/{project}/bug-modules', {
          params: { path: { project: project() } },
          signal,
        }),
      ),
  })
}
