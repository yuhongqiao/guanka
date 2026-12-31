import { describe, expect, it } from 'vitest'
import {
  activeSort,
  ariaSort,
  listOffset,
  listPageSize,
  nextSort,
  pageNumbers,
  pagerState,
} from './list-query'
import { shortCommit } from './commit'

describe('list address', () => {
  it('reads a page offset and ignores anything else', () => {
    expect(listOffset('40')).toBe(40)
    expect(listOffset('0')).toBe(0)
    expect(listOffset('-4')).toBe(0)
    expect(listOffset('1.5')).toBe(0)
    expect(listOffset('2147483648')).toBe(0)
    expect(listOffset('nope')).toBe(0)
    expect(listOffset(undefined)).toBe(0)
  })

  it('accepts only supported page sizes from the address', () => {
    expect(listPageSize('50')).toBe(50)
    expect(listPageSize('100')).toBe(100)
    for (const value of [undefined, '20', '0', '200', '100.0', ['50']])
      expect(listPageSize(value)).toBe(20)
  })

  it('keeps both ends and the current page in a fixed window', () => {
    expect(pageNumbers(3, 7)).toEqual([1, 2, 3, 4, 5, 6, 7])
    expect(pageNumbers(1, 12)).toEqual([1, 2, 3, 4, 5, 'after', 12])
    expect(pageNumbers(6, 12)).toEqual([1, 'before', 5, 6, 7, 'after', 12])
    expect(pageNumbers(12, 12)).toEqual([1, 'before', 8, 9, 10, 11, 12])
    expect(pageNumbers(501, 1000000)).toHaveLength(7)
  })

  it('sorts ascending on the first click and flips after that', () => {
    expect(nextSort('', '', 'number')).toEqual({ sort: 'number', order: 'asc' })
    expect(nextSort('number', 'asc', 'number')).toEqual({ sort: 'number', order: 'desc' })
    expect(nextSort('number', 'desc', 'number')).toEqual({ sort: 'number', order: 'asc' })
    expect(nextSort('number', 'desc', 'name')).toEqual({ sort: 'name', order: 'asc' })
  })

  it('marks aria-sort only when the address names that column and a direction', () => {
    expect(ariaSort('', '', 'number')).toBe('none')
    expect(ariaSort('number', '', 'number')).toBe('none')
    expect(ariaSort('number', 'asc', 'number')).toBe('ascending')
    expect(ariaSort('number', 'desc', 'number')).toBe('descending')
    expect(ariaSort('number', 'asc', 'name')).toBe('none')
  })

  it('uses the column the list already sorts by when the address has no sort', () => {
    expect(activeSort('', '', 'number', 'desc')).toEqual({ sort: 'number', order: 'desc' })
    expect(activeSort('severity', 'asc', 'number', 'desc')).toEqual({
      sort: 'severity',
      order: 'asc',
    })
    expect(activeSort('', '')).toEqual({ sort: '', order: '' })
  })

  it('hides the bar on one page and keeps going when the total is unknown', () => {
    expect(pagerState(0, 20).visible).toBe(false)
    expect(pagerState(0, 21)).toMatchObject({ page: 1, pages: 2, visible: true, last: false })
    expect(pagerState(20, 60)).toMatchObject({ page: 2, pages: 3, visible: true, last: false })
    expect(pagerState(40, 60)).toMatchObject({ page: 3, pages: 3, visible: true, last: true })
    expect(pagerState(0, null, 20, true)).toMatchObject({
      page: 1,
      pages: null,
      visible: true,
      last: false,
    })
    expect(pagerState(20, null, 20, false)).toMatchObject({
      page: 2,
      pages: null,
      visible: true,
      last: true,
    })
    expect(pagerState(0, null, 20, false).visible).toBe(false)
  })
})

describe('short commit', () => {
  it('keeps a short value and shows the first 7 characters of a long one', () => {
    expect(shortCommit('abc1234')).toBe('abc1234')
    expect(shortCommit('0123456789abcdef0123456789abcdef01234567')).toBe('0123456')
  })
})
