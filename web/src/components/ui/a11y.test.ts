import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, ref } from 'vue'
import DetailLayout from '@/components/DetailLayout.vue'
import { i18n } from '@/i18n'
import Dialog from './dialog.vue'
import Sheet from './sheet.vue'
import Tabs from './tabs.vue'

const Host = defineComponent({
  components: { AppDialog: Dialog, AppSheet: Sheet, AppTabs: Tabs, DetailLayout },
  setup() {
    const open = ref(true)
    const sheet = ref(true)
    const tab = ref('one')
    return { open, sheet, tab }
  },
  template: `
    <AppDialog :open="open" title="跳过阶段" @close="open = false">
      <button type="button">里面</button>
    </AppDialog>
    <AppTabs v-model="tab" :tabs="[{ id: 'one', label: '基本' }, { id: 'two', label: '成员' }]" />
    <p>{{ tab }}</p>
    <AppSheet :open="sheet" title="新建" @close="sheet = false">抽屉里</AppSheet>
    <DetailLayout>
      正文
      <template #aside>属性</template>
      <template #below>讨论</template>
    </DetailLayout>
  `,
})

describe('dialog and tabs', () => {
  it('traps the dialog as a modal and closes it with Escape', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    const dialog = document.body.querySelector('[aria-label="跳过阶段"]')
    expect(dialog?.getAttribute('role')).toBe('dialog')
    expect(dialog?.getAttribute('aria-modal')).toBe('true')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await wrapper.vm.$nextTick()
    expect(document.body.querySelector('[aria-label="新建"]')).toBeNull()
    expect(document.body.querySelector('[aria-label="跳过阶段"]')).not.toBeNull()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await wrapper.vm.$nextTick()
    expect(document.body.querySelector('[aria-label="跳过阶段"]')).toBeNull()
    wrapper.unmount()
  })

  it('exposes tabs as a tablist', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    expect(wrapper.find('[role="tablist"]').exists()).toBe(true)
    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(2)
    await tabs[1]?.trigger('click')
    expect(wrapper.text()).toContain('two')
    const sheet = document.body.querySelector('[aria-label="新建"]')
    expect(sheet?.getAttribute('aria-modal')).toBe('true')
    expect(sheet?.textContent).toContain('抽屉里')
    expect(wrapper.get('[data-testid="detail-body"]').text()).toContain('正文')
    expect(wrapper.get('[data-testid="detail-aside"]').text()).toContain('属性')
    expect(wrapper.get('[data-testid="detail-below"]').text()).toContain('讨论')
    wrapper.unmount()
  })
})
