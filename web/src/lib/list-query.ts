/** Shared list address rules: sort, search wait, and the pager. */

export const searchWaitMs = 300

export function listOffset(value: unknown) {
  const text = typeof value === 'string' ? value : ''
  const n = Number(text)
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0
}

export function nextSort(currentSort: string, currentOrder: string, key: string) {
  const order = currentSort === key && currentOrder === 'asc' ? 'desc' : 'asc'
  return { sort: key, order }
}

export function ariaSort(currentSort: string, currentOrder: string, key: string) {
  if (currentSort !== key || (currentOrder !== 'asc' && currentOrder !== 'desc')) {
    return 'none' as const
  }
  return currentOrder === 'desc' ? ('descending' as const) : ('ascending' as const)
}

/** The address sort, or the column the list already uses when the address names none. */
export function activeSort(
  currentSort: string,
  currentOrder: string,
  fallbackSort = '',
  fallbackOrder = '',
) {
  if (currentSort !== '') return { sort: currentSort, order: currentOrder }
  return { sort: fallbackSort, order: fallbackOrder }
}

/** Hide the bar when the list is one page. `pages` is null when the total is unknown. */
export function pagerState(
  offset: number,
  total: number | null | undefined,
  pageSize = 20,
  hasNext?: boolean,
) {
  const size = pageSize > 0 ? pageSize : 20
  const page = Math.floor(Math.max(0, offset) / size) + 1
  const known = typeof total === 'number' && Number.isFinite(total) && total >= 0
  if (!known) {
    return {
      page,
      pages: null as number | null,
      pageSize: size,
      visible: page > 1 || hasNext === true,
      last: hasNext !== true,
    }
  }
  const pages = Math.max(1, Math.ceil(total / size))
  return {
    page,
    pages,
    pageSize: size,
    visible: pages > 1,
    last: page >= pages,
  }
}
