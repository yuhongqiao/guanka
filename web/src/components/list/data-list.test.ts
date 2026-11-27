import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { i18n } from '@/i18n'
import DataList from './DataList.vue'

describe('DataList', () => {
  it('keeps search, sort, page and page size in the address', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }],
    })
    await router.push('/')
    await router.isReady()
    const wrapper = mount(DataList, {
      props: {
        columns: [{ key: 'code', label: '编号' }],
        rows: [{ id: '1', cells: { code: 'REQ-1' } }],
        total: 40,
      },
      global: { plugins: [i18n, router] },
    })
    expect(wrapper.text()).toContain('REQ-1')
    await wrapper.get('input[type="search"]').setValue('退货')
    await wrapper.get('input[type="search"]').trigger('change')
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBe('退货')
    await wrapper.get('thead button').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.sort).toBe('code')
    await wrapper.get('select').setValue('50')
    await flushPromises()
    expect(router.currentRoute.value.query.size).toBe('50')
    expect(wrapper.text()).not.toContain('还没有内容')

    const empty = mount(DataList, {
      props: { columns: [], rows: [], total: 0 },
      global: { plugins: [i18n, router] },
    })
    expect(empty.text()).toContain('还没有内容')
  })
})
