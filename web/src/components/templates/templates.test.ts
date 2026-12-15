import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, ref } from 'vue'
import { i18n } from '@/i18n'
import DetailPage from './DetailPage.vue'
import FilterBar from './FilterBar.vue'
import ListPage from './ListPage.vue'
import PhaseMark from './PhaseMark.vue'
import SettingsPage from './SettingsPage.vue'
import WorkbenchPage from './WorkbenchPage.vue'

const Host = defineComponent({
  components: { ListPage, FilterBar, DetailPage, WorkbenchPage, SettingsPage, PhaseMark },
  setup() {
    const view = ref('all')
    const open = ref(false)
    return { view, open }
  },
  template: `
    <ListPage title="缺陷" :total="32" :views="[{ id: 'all', label: '全部' }, { id: 'mine', label: '指派给我' }]" :view="view" @update:view="view = $event">
      <template #actions><button type="button">提缺陷</button></template>
      <template #filters>
        <FilterBar clearable @clear="open = true">
          <span>状态</span>
          <template #more><span>版本</span></template>
        </FilterBar>
      </template>
      <template #chips><span class="chip">状态=激活</span></template>
      <template #batch><span>已选 2 条</span><button type="button">指派</button></template>
      <p v-if="open">已清除</p>
      <p>BUG-12</p>
      <template #pager>共 32 条</template>
    </ListPage>
    <DetailPage :crumbs="[{ label: '门店', to: '/projects/shop' }, { label: 'REQ-012' }]">
      <template #title><h1>REQ-012 报表</h1></template>
      <template #actions><button type="button">编辑</button></template>
      <template #steps><p>阶段条</p></template>
      正文
      <template #aside>优先级</template>
    </DetailPage>
    <WorkbenchPage title="看板">
      <template #actions><button type="button">登记需求</button></template>
      <template #metrics><a href="/bugs">未关闭 3</a></template>
      矩阵
      <template #aside>阻塞</template>
    </WorkbenchPage>
    <SettingsPage>
      <template #nav><a href="#general">基本</a></template>
      <p>表单</p>
    </SettingsPage>
    <PhaseMark status="passed" label="上线" />
    <p>{{ view }}</p>
  `,
})

describe('page templates', () => {
  it('renders the list, detail, workbench and settings frames', async () => {
    const wrapper = mount(Host, {
      global: {
        plugins: [i18n],
        stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } },
      },
    })
    expect(wrapper.text()).toContain('缺陷')
    expect(wrapper.text()).toContain('32')
    expect(wrapper.text()).toContain('BUG-12')
    expect(wrapper.text()).toContain('已选 2 条')
    expect(wrapper.text()).toContain('共 32 条')
    await wrapper.get('button[role="tab"]').trigger('click')
    expect(wrapper.text()).toContain('all')
    const mine = wrapper.findAll('button[role="tab"]')[1]
    await mine?.trigger('click')
    expect(wrapper.text()).toContain('mine')

    await wrapper.get('button').trigger('click')
    const more = wrapper.findAll('button').find((button) => button.text() === '更多筛选')
    await more?.trigger('click')
    expect(wrapper.text()).toContain('版本')
    expect(more?.attributes('aria-expanded')).toBe('true')
    await wrapper.get('.filter-more').trigger('keydown.esc')
    expect(wrapper.find('.filter-more').exists()).toBe(false)
    expect(more?.attributes('aria-expanded')).toBe('false')
    const clear = wrapper.findAll('button').find((button) => button.text() === '清除')
    await clear?.trigger('click')
    expect(wrapper.text()).toContain('已清除')

    expect(wrapper.text()).toContain('REQ-012 报表')
    expect(wrapper.text()).toContain('阶段条')
    expect(wrapper.get('[data-testid="detail-aside"]').text()).toContain('优先级')
    expect(wrapper.text()).toContain('未关闭 3')
    expect(wrapper.text()).toContain('表单')
    expect(wrapper.get('.phase-cell').attributes('data-status')).toBe('passed')
    expect(wrapper.get('.phase-cell').attributes('title')).toContain('上线')
    expect(wrapper.get('.phase-cell').attributes('title')).toContain('已通过')
  })
})
