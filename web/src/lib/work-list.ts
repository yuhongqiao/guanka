import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, call } from '@/api/client'
import { activeSort, ariaSort, listOffset, listPageSize, nextSort } from '@/lib/list-query'
import { canWork, projectWritable } from '@/lib/phases'

// Keep the original queue and page when opening a ticket from the workbench.
export function useWorkbenchReturn() {
  const route = useRoute()
  const router = useRouter()
  return computed(() => {
    const project = route.params.project
    const back = router.options.history.state.back
    if (typeof project !== 'string' || typeof back !== 'string') return
    if (back !== '/my' && !back.startsWith('/my?')) return
    const { query } = router.resolve(back)
    if (query.project === project) return back
    if (query.project && query.scope !== 'all') return
    const scope = back === '/my' ? undefined : 'all'
    return router.resolve({ name: 'my', query: { ...query, project, scope } }).fullPath
  })
}

// Keep the detail URL shareable; only restore this project's own list.
export function useListReturn(list: 'requirements' | 'bugs') {
  const route = useRoute()
  const back = useRouter().options.history.state.back
  const path = `/projects/${route.params.project}/${list}`
  return typeof back === 'string' && back.startsWith(path + '?') ? back : path
}

export function useListPaging() {
  const route = useRoute()
  const router = useRouter()
  const pageSize = computed(() => listPageSize(route.query.size))
  const offset = computed(() => {
    const start = listOffset(route.query.offset)
    return start - (start % pageSize.value)
  })
  function setQuery(patch: Record<string, string | undefined>, reset = true) {
    const query = { ...route.query, ...patch }
    if (reset) delete query.offset
    delete query.page
    void router.replace({ query })
  }
  function setOffset(value: number, size = pageSize.value) {
    setQuery(
      { offset: value ? String(value) : undefined, size: size === 20 ? undefined : String(size) },
      false,
    )
  }
  return { offset, pageSize, setOffset, setQuery }
}

export function useListAddress(keys: string[], defaultSort = '', defaultOrder = '') {
  const route = useRoute()
  const { offset, pageSize, setOffset, setQuery } = useListPaging()
  const selected = ref<string[]>([])
  const filters = computed(() => {
    const values: Record<string, string> = {}
    for (const key of keys) {
      const value = route.query[key]
      if (typeof value === 'string' && value) values[key] = value
    }
    return values
  })
  const filtered = computed(() => Object.keys(filters.value).length > 0)
  const sorting = computed(() =>
    activeSort(
      typeof route.query.sort === 'string' ? route.query.sort : '',
      typeof route.query.order === 'string' ? route.query.order : '',
      defaultSort,
      defaultOrder,
    ),
  )
  const query = computed(() => ({
    ...filters.value,
    ...(sorting.value.sort
      ? { sort: sorting.value.sort, order: sorting.value.order || defaultOrder || 'asc' }
      : {}),
  }))
  const paging = computed(() => ({
    limit: String(pageSize.value),
    offset: offset.value ? String(offset.value) : undefined,
  }))
  watch(
    () => route.fullPath,
    () => {
      selected.value = []
    },
  )
  function clearFilters() {
    setQuery(Object.fromEntries(keys.map((key) => [key, undefined])))
  }
  function toggleSort(key: string) {
    setQuery(nextSort(sorting.value.sort, sorting.value.order, key))
  }
  function headerSort(key: string) {
    return ariaSort(sorting.value.sort, sorting.value.order, key)
  }
  return {
    filters,
    filtered,
    query,
    paging,
    pageSize,
    offset,
    selected,
    setQuery,
    clearFilters,
    setOffset,
    toggleSort,
    headerSort,
  }
}

export function useProjectLists(
  project: Ref<string>,
  membersEnabled: Ref<boolean> = ref(true),
  versionsEnabled = membersEnabled,
  projectEnabled = true,
) {
  const path = computed(() => ({ project: project.value }))
  const { data: projectInfo } = useQuery({
    queryKey: computed(() => ['projects', project.value, 'project']),
    enabled: projectEnabled,
    queryFn: () => call(api.GET('/api/projects/{project}', { params: { path: path.value } })),
  })
  const { data: versions, isPending: versionsPending } = useQuery({
    queryKey: computed(() => ['projects', project.value, 'versions']),
    enabled: versionsEnabled,
    staleTime: 30000,
    queryFn: ({ signal }) =>
      call(api.GET('/api/projects/{project}/versions', { params: { path: path.value }, signal })),
  })
  const { data: members } = useQuery({
    queryKey: computed(() => ['projects', project.value, 'members']),
    enabled: membersEnabled,
    staleTime: 30000,
    queryFn: ({ signal }) =>
      call(api.GET('/api/projects/{project}/members', { params: { path: path.value }, signal })),
  })
  const people = computed(() => (members.value?.items ?? []).filter((m) => m.status === 'active'))
  const worker = computed(
    () => projectWritable(projectInfo.value?.status) && canWork(projectInfo.value?.myRole),
  )
  return { projectInfo, versions, versionsPending, people, worker }
}

export function saveCSV(file: { body: string; filename: string }) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([file.body], { type: 'text/csv;charset=utf-8' }))
  link.download = file.filename
  link.click()
  URL.revokeObjectURL(link.href)
}

export function useQuickEntry(accept: string[], start: (kind: string) => void) {
  const route = useRoute()
  const router = useRouter()
  watch(
    () => route.query.create,
    (kind) => {
      if (typeof kind !== 'string' || !accept.includes(kind)) return
      start(kind)
      void router.replace({ query: { ...route.query, create: undefined } })
    },
    { immediate: true },
  )
}
