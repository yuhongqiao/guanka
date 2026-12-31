import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import ListPager from './ListPager.vue'
import SearchField from './SearchField.vue'
import SortHeader from './SortHeader.vue'

afterEach(() => {
  vi.useRealTimers()
  i18n.global.locale.value = 'zh-CN'
})

function pager(props: {
  offset: number
  total?: number | null
  pageSize?: number
  hasNext?: boolean
}) {
  return mount(ListPager, { props, global: { plugins: [i18n] } })
}

describe('list pager', () => {
  it('shows the first, middle, and last page, and hides a single page', async () => {
    const first = pager({ offset: 0, total: 60 })
    expect(first.get('[data-testid="list-pager"]').text()).toContain('第 1 / 3 页')
    expect(first.get('[aria-label="上一页"]').attributes('disabled')).toBeDefined()
    expect(first.get('[aria-label="下一页"]').attributes('disabled')).toBeUndefined()
    await first.get('[aria-label="下一页"]').trigger('click')
    expect(first.emitted('update:offset')?.[0]).toEqual([20])

    const middle = pager({ offset: 20, total: 60 })
    expect(middle.text()).toContain('第 2 / 3 页')
    expect(middle.get('[aria-current="page"]').text()).toBe('2')
    expect(middle.get('[aria-label="下一页"]').attributes('disabled')).toBeUndefined()
    await middle.get('[aria-label="上一页"]').trigger('click')
    expect(middle.emitted('update:offset')?.[0]).toEqual([0])

    const last = pager({ offset: 40, total: 59 })
    expect(last.text()).toContain('第 3 / 3 页')
    expect(last.text()).toContain('41–59')
    expect(last.get('[aria-label="下一页"]').attributes('disabled')).toBeDefined()

    const only = pager({ offset: 0, total: 20 })
    expect(only.find('[data-testid="list-pager"]').exists()).toBe(false)
  })

  it('jumps directly, skips five pages and ignores invalid and duplicate jumps', async () => {
    const bar = pager({ offset: 100, total: 221 })
    expect(bar.text()).toContain('共 221 条')
    await bar.get('[aria-current="page"]').trigger('click')
    for (const bad of ['', '-1', '0', '6', '2.5', '13', '1e1', 'xyz']) {
      await bar.get('input').setValue(bad)
      await bar.get('form').trigger('submit')
    }
    expect(bar.emitted('update:offset')).toBeFalsy()
    await bar.get('input').setValue('8')
    await bar.get('form').trigger('submit')
    await bar.get('[aria-label="第 12 页"]').trigger('click')
    await bar.get('[aria-label="向前 5 页"]').trigger('click')
    await bar.get('[aria-label="向后 5 页"]').trigger('click')
    expect(bar.emitted('update:offset')).toEqual([[140], [220], [0], [200]])
  })

  it('keeps the first visible item in the new page and lets a single page shrink again', async () => {
    const bar = pager({ offset: 60, total: 96 })
    await bar.get('select').setValue('50')
    expect(bar.emitted('update:offset')).toEqual([[50, 50]])
    await bar.setProps({ offset: 0, pageSize: 100 })
    expect(bar.text()).toContain('1–96')
    await bar.get('select').setValue('20')
    expect(bar.emitted('update:offset')?.at(-1)).toEqual([0, 20])
  })

  it('returns to the last valid offset if the last row disappears', async () => {
    const bar = pager({ offset: 100, pageSize: 50, total: 101 })
    await bar.setProps({ total: 100 })
    expect(bar.emitted('update:offset')).toEqual([[50]])
    await bar.setProps({ total: 0 })
    expect(bar.emitted('update:offset')?.at(-1)).toEqual([0])
  })

  it('uses the English page line and a page number when the total is unknown', () => {
    i18n.global.locale.value = 'en'
    const english = pager({ offset: 20, total: 80 })
    expect(english.text()).toContain('Page 2 of 4')

    i18n.global.locale.value = 'zh-CN'
    const unknown = pager({ offset: 20, total: null, hasNext: true })
    expect(unknown.text()).toContain('第 2 页')
    expect(unknown.text()).not.toContain('/')
  })
})

describe('search field', () => {
  it('waits 300ms, searches on enter, and drops the word when the box is cleared', async () => {
    vi.useFakeTimers()
    const field = mount(SearchField, {
      props: { modelValue: '', label: '搜索编号或名称', testid: 'q' },
    })
    const input = field.get('input')
    expect(input.attributes('placeholder')).toBe('搜索编号或名称')
    expect(input.attributes('aria-label')).toBe('搜索编号或名称')

    await input.setValue('退货')
    expect(field.emitted('search')).toBeFalsy()
    await vi.advanceTimersByTimeAsync(299)
    expect(field.emitted('search')).toBeFalsy()
    await vi.advanceTimersByTimeAsync(1)
    expect(field.emitted('search')?.[0]).toEqual(['退货'])

    await input.setValue('甲')
    await input.trigger('keydown.enter')
    expect(field.emitted('search')?.at(-1)).toEqual(['甲'])
    await vi.advanceTimersByTimeAsync(300)
    expect(field.emitted('search')).toHaveLength(2)

    await input.setValue('乙')
    await input.setValue('')
    expect(field.emitted('search')?.at(-1)).toEqual([''])
    await vi.advanceTimersByTimeAsync(300)
    expect(field.emitted('search')?.filter((item) => item[0] === '乙')).toHaveLength(0)
  })

  it('clears a pending word when the address drops the query', async () => {
    vi.useFakeTimers()
    const field = mount(SearchField, { props: { modelValue: '接口', label: '搜索标题或路径' } })
    await field.get('input').setValue('收银')
    await field.setProps({ modelValue: '' })
    await flushPromises()
    expect((field.get('input').element as HTMLInputElement).value).toBe('')
    await vi.advanceTimersByTimeAsync(300)
    expect(field.emitted('search') ?? []).toHaveLength(0)
  })
})

describe('sort header', () => {
  function header(order: 'none' | 'ascending' | 'descending') {
    return mount(SortHeader, { props: { order }, slots: { default: '编号' } })
  }

  it('shows an up arrow when ascending and a down arrow when descending', async () => {
    const up = header('ascending')
    expect(up.get('th').attributes('aria-sort')).toBe('ascending')
    expect(up.get('.sort-mark').attributes('aria-hidden')).toBe('true')
    expect(up.get('.sort-up').element.closest('[aria-hidden="true"]')).toBeTruthy()
    expect(up.find('.sort-down').exists()).toBe(false)
    expect(up.find('.sort-hint').exists()).toBe(false)
    expect(up.get('button').classes()).toContain('sort-button')
    await up.get('button').trigger('click')
    expect(up.emitted('sort')).toHaveLength(1)

    const down = header('descending')
    expect(down.get('th').attributes('aria-sort')).toBe('descending')
    expect(down.find('.sort-down').exists()).toBe(true)
    expect(down.find('.sort-up').exists()).toBe(false)
    expect(down.get('.sort-mark').attributes('aria-hidden')).toBe('true')
  })

  it('reserves the arrow and only hints that an unsorted column can sort', () => {
    const idle = header('none')
    expect(idle.get('th').attributes('aria-sort')).toBe('none')
    expect(idle.find('.sort-up').exists()).toBe(false)
    expect(idle.find('.sort-down').exists()).toBe(false)
    expect(idle.get('.sort-hint').classes()).toContain('sort-hint')
    expect(idle.get('.sort-mark').attributes('aria-hidden')).toBe('true')

    const css = readFileSync(
      join(dirname(fileURLToPath(import.meta.url)), '../styles/main.css'),
      'utf8',
    )
    expect(css).toMatch(/\.sort-button\s*\{[^}]*cursor:\s*pointer/)
    expect(css).toMatch(/\.sort-button:hover\s*\{[^}]*color:\s*var\(--color-ink\)/)
    expect(css).toMatch(/\.sort-mark\s*\{[^}]*width:\s*12px/)
  })
})
