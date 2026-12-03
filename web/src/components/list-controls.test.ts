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
    const buttons = first.findAll('button')
    expect((buttons[0]?.element as HTMLButtonElement).disabled).toBe(true)
    expect((buttons[1]?.element as HTMLButtonElement).disabled).toBe(false)
    await buttons[1]?.trigger('click')
    expect(first.emitted('update:offset')?.[0]).toEqual([20])

    const middle = pager({ offset: 20, total: 60 })
    expect(middle.text()).toContain('第 2 / 3 页')
    const middleButtons = middle.findAll('button')
    expect((middleButtons[0]?.element as HTMLButtonElement).disabled).toBe(false)
    expect((middleButtons[1]?.element as HTMLButtonElement).disabled).toBe(false)
    await middleButtons[0]?.trigger('click')
    expect(middle.emitted('update:offset')?.[0]).toEqual([0])

    const last = pager({ offset: 40, total: 60 })
    expect(last.text()).toContain('第 3 / 3 页')
    expect((last.findAll('button')[1]?.element as HTMLButtonElement).disabled).toBe(true)

    const only = pager({ offset: 0, total: 20 })
    expect(only.find('[data-testid="list-pager"]').exists()).toBe(false)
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
  it('is a button on a header that carries aria-sort', async () => {
    const header = mount(SortHeader, {
      props: { order: 'ascending' },
      slots: { default: '编号' },
    })
    expect(header.get('th').attributes('aria-sort')).toBe('ascending')
    await header.get('button').trigger('click')
    expect(header.emitted('sort')).toHaveLength(1)
  })
})
