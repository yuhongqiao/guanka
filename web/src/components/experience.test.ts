/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import AsyncState from '@/components/AsyncState.vue'
import PassStamp from '@/components/PassStamp.vue'
import ToastHost from '@/components/ToastHost.vue'
import PhaseMark from '@/components/templates/PhaseMark.vue'
import Button from '@/components/ui/button.vue'
import Dialog from '@/components/ui/dialog.vue'
import Sheet from '@/components/ui/sheet.vue'
import { i18n } from '@/i18n'
import { onAppKey } from '@/lib/keys'
import { SKELETON_DELAY } from '@/lib/motion'
import { clearToasts, notify, toasts, UNDO_MS } from '@/lib/toast'

const Host = defineComponent({
  components: { AppDialog: Dialog, AppSheet: Sheet, PassStamp },
  props: {
    sheet: { type: Boolean, default: false },
    stamp: { type: Boolean, default: false },
  },
  setup() {
    return { open: ref(false) }
  },
  template: `
    <button type="button" data-testid="open" @click="open = true">打开</button>
    <AppDialog :open="open" title="确认" @close="open = false">
      <button type="button" data-testid="inside">里面</button>
    </AppDialog>
    <AppSheet :open="sheet" title="抽屉">内容</AppSheet>
    <PassStamp v-if="stamp" play />
  `,
})

function stubMotion(reduced: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: reduced && query.includes('prefers-reduced-motion'),
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }))
}

afterEach(() => {
  clearToasts()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('reduced motion', () => {
  it('drops movement and scale from overlays and the stamp', async () => {
    stubMotion(true)
    const wrapper = mount(Host, { props: { sheet: true, stamp: true }, attachTo: document.body })
    await wrapper.get('[data-testid="open"]').trigger('click')
    await nextTick()
    const dialog = document.body.querySelector('.dialog-panel')
    const sheet = document.body.querySelector('.sheet-panel')
    expect(dialog?.getAttribute('data-motion')).toBe('fade')
    expect(dialog?.className).not.toContain('motion-pop')
    expect(sheet?.getAttribute('data-motion')).toBe('fade')
    expect(sheet?.className).not.toContain('motion-drawer')
    const stamp = wrapper.get('[data-stamp="pass"]')
    expect(stamp.attributes('data-motion')).toBe('fade')
    expect(wrapper.find('[data-testid="pass-ripple"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the stylesheet from translating or scaling when motion is reduced', () => {
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    const block = css.slice(css.indexOf('prefers-reduced-motion'))
    expect(block).toContain('transform: none')
    expect(block).toContain('animation: none')
    expect(block).toContain('transition-property: opacity')
  })
})

describe('overlay focus', () => {
  it('returns focus to the button that opened the dialog', async () => {
    stubMotion(false)
    const wrapper = mount(Host, { attachTo: document.body })
    const opener = wrapper.get('[data-testid="open"]').element as HTMLButtonElement
    opener.focus()
    opener.click()
    await nextTick()
    expect(document.body.querySelector('[data-overlay]')).not.toBeNull()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="inside"]').element)
    document
      .querySelector('[aria-label="确认"]')
      ?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    await nextTick()
    expect(document.body.querySelector('[aria-label="确认"]')).toBeNull()
    expect(document.activeElement).toBe(opener)
    wrapper.unmount()
  })
})

describe('toast undo', () => {
  it('accepts undo for five seconds and then drops it', async () => {
    vi.useFakeTimers()
    const undo = vi.fn()
    const host = mount(ToastHost, {
      attachTo: document.body,
      global: { plugins: [i18n] },
    })
    notify('已移出', { undo })
    await nextTick()
    expect(host.text()).toContain('撤销')
    await vi.advanceTimersByTimeAsync(UNDO_MS - 1)
    expect(toasts.value).toHaveLength(1)
    await host.get('button').trigger('click')
    expect(undo).toHaveBeenCalledOnce()
    expect(toasts.value).toHaveLength(0)

    const late = vi.fn()
    notify('已解除', { undo: late })
    await nextTick()
    await vi.advanceTimersByTimeAsync(UNDO_MS)
    expect(host.text()).not.toContain('撤销')
    expect(late).not.toHaveBeenCalled()
    host.unmount()
  })

  it('shows the stamp only when the notice asks for it', async () => {
    const host = mount(ToastHost, {
      attachTo: document.body,
      global: { plugins: [i18n] },
    })
    notify('已保存')
    await nextTick()
    expect(host.find('[data-stamp="pass"]').exists()).toBe(false)
    notify('已打基线', { stamp: true })
    await nextTick()
    expect(host.find('[data-stamp="pass"]').exists()).toBe(true)
    host.unmount()
  })
})

describe('skeleton delay', () => {
  it('stays hidden until the load has lasted 300ms', async () => {
    vi.useFakeTimers()
    const wrapper = mount(AsyncState, {
      props: { pending: true, error: null },
      slots: { default: '<p>内容</p>' },
      global: { plugins: [i18n] },
    })
    expect(wrapper.find('[data-testid="skeleton"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('加载中')
    await vi.advanceTimersByTimeAsync(SKELETON_DELAY - 1)
    expect(wrapper.find('[data-testid="skeleton"]').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.find('[data-testid="skeleton"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('加载中')

    await wrapper.setProps({ pending: false })
    expect(wrapper.find('[data-testid="skeleton"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('内容')
    wrapper.unmount()
  })
})

describe('pass stamp', () => {
  it('appears only for a passed gate or matrix cell, and for a baseline notice', () => {
    const passed = mount(PhaseMark, {
      props: { status: 'passed', label: '需求', stamp: true },
      global: { plugins: [i18n] },
    })
    expect(passed.find('[data-stamp="pass"]').exists()).toBe(true)
    passed.unmount()

    const running = mount(PhaseMark, {
      props: { status: 'in_progress', label: '需求', stamp: true },
      global: { plugins: [i18n] },
    })
    expect(running.find('[data-stamp="pass"]').exists()).toBe(false)
    running.unmount()

    const plain = mount(PhaseMark, {
      props: { status: 'passed', label: '上线' },
      global: { plugins: [i18n] },
    })
    expect(plain.find('[data-stamp="pass"]').exists()).toBe(false)
    expect(plain.get('.phase-cell').attributes('data-status')).toBe('passed')
    plain.unmount()
  })
})

describe('pending button', () => {
  it('keeps its label and width while the spinner shows', () => {
    const wrapper = mount(Button, {
      props: { pending: true },
      slots: { default: '保存' },
    })
    expect(wrapper.text()).toContain('保存')
    expect(wrapper.attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="button-pending"]').exists()).toBe(true)
    const label = wrapper.get('span')
    expect(label.element.className).not.toContain('hidden')
    wrapper.unmount()
  })
})

describe('keyboard', () => {
  it('submits the focused form with ctrl+enter and closes the top menu with escape', () => {
    const form = document.createElement('form')
    const input = document.createElement('input')
    const submitted = vi.fn()
    form.requestSubmit = submitted
    form.append(input)
    document.body.append(form)
    input.addEventListener('keydown', onAppKey)
    input.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }),
    )
    expect(submitted).toHaveBeenCalledOnce()

    const menu = document.createElement('details')
    menu.open = true
    document.body.append(menu)
    onAppKey(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(menu.open).toBe(false)
    form.remove()
    menu.remove()
  })
})
