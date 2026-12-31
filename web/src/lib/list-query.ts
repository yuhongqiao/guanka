/** Shared list address rules: sort, search wait, and the pager. */

export const searchWaitMs = 300

export function listPageSize(value: unknown) {
  return value === '50' || value === '100' ? Number(value) : 20
}

export function pageNumbers(page: number, pages: number): (number | 'before' | 'after')[] {
  if (pages <= 7) return Array.from({ length: pages }, (_, i) => i + 1)
  if (page <= 4) return [1, 2, 3, 4, 5, 'after', pages]
  if (page >= pages - 3) return [1, 'before', pages - 4, pages - 3, pages - 2, pages - 1, pages]
  return [1, 'before', page - 1, page, page + 1, 'after', pages]
}

export function listOffset(value: unknown) {
  const text = typeof value === 'string' ? value : ''
  const n = Number(text)
  return Number.isInteger(n) && n > 0 && n <= 2147483647 ? n : 0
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

/** Keep the size selector available after switching to a larger page. `pages` is null when the total is unknown. */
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
    visible: pages > 1 || size > 20,
    last: page >= pages,
  }
}
