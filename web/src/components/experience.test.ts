/// <reference types="node" />
import { readdirSync, readFileSync } from 'node:fs'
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
import { ApiError } from '@/api/client'
import { i18n } from '@/i18n'
import { onAppKey } from '@/lib/keys'
import { SKELETON_DELAY } from '@/lib/motion'
import ConfirmHost from '@/components/ConfirmHost.vue'
import { confirm } from '@/lib/confirm'
import { clearToasts, defer, dropDeferred, notify, succeeded, toasts, UNDO_MS } from '@/lib/toast'

const Host = defineComponent({
  components: { AppDialog: Dialog, AppSheet: Sheet, PassStamp, ConfirmHost },
  props: {
    sheet: { type: Boolean, default: false },
    stamp: { type: Boolean, default: false },
  },
  setup() {
    return { open: ref(false), which: ref(''), sheetOpen: ref(false) }
  },
  template: `
    <button type="button" data-testid="open" @click="open = true">打开</button>
    <AppDialog :open="open" title="确认" @close="open = false">
      <button type="button" data-testid="inside">里面</button>
    </AppDialog>
    <AppSheet :open="sheet" title="抽屉">内容</AppSheet>
    <PassStamp v-if="stamp" play />
    <button type="button" data-testid="open-field" @click="which = 'field'">字段</button>
    <button type="button" data-testid="open-action" @click="which = 'action'">动作</button>
    <button type="button" data-testid="open-read" @click="which = 'read'">只读</button>
    <AppDialog :open="which === 'field'" title="编辑" @close="which = ''">
      <input name="locked" disabled />
      <input name="first" />
      <template #footer><button type="button" class="bg-primary">保存</button></template>
    </AppDialog>
    <AppDialog :open="which === 'action'" title="提交" @close="which = ''">
      <p>没有要填的</p>
      <template #footer>
        <button type="button" class="bg-danger">删除</button>
        <button type="button" class="bg-primary">保存</button>
      </template>
    </AppDialog>
    <AppDialog :open="which === 'read'" title="版本历史" @close="which = ''">
      <p>只读</p>
    </AppDialog>
    <button type="button" data-testid="open-sheet" @click="sheetOpen = true">编辑</button>
    <AppSheet :open="sheetOpen" title="编辑部门" @close="sheetOpen = false">
      <input name="dept-name" />
    </AppSheet>
    <ConfirmHost />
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
  dropDeferred()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('reduced motion', () => {
  it('drops movement and scale from overlays and the stamp', async () => {
    stubMotion(true)
    const wrapper = mount(Host, {
      props: { sheet: true, stamp: true },
      attachTo: document.body,
      global: { plugins: [i18n] },
    })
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
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    const opener = wrapper.get('[data-testid="open"]').element as HTMLButtonElement
    opener.focus()
    opener.click()
    await nextTick()
    expect(document.body.querySelector('[data-overlay]')).not.toBeNull()
    expect(document.activeElement?.getAttribute('aria-label')).toBe('关闭')
    expect(wrapper.find('[data-testid="inside"]').exists()).toBe(true)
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
  it('combines repeated success notices without losing an undo action', () => {
    const action = notify('saved', { undo: vi.fn() })
    succeeded('saved')
    const latest = succeeded('saved')
    expect(toasts.value.map((item) => item.id)).toEqual([action, latest])
  })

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

  it('shows an empty card for a missing record and a retry for other errors', () => {
    const missing = mount(AsyncState, {
      props: {
        pending: false,
        error: new ApiError(404, 'NOT_FOUND', 'gone'),
        missingTo: '/projects/shop/tasks',
        missingLabel: '回到任务列表',
      },
      global: {
        plugins: [i18n],
        stubs: {
          RouterLink: { props: ['to'], template: '<a class="go-person" :href="to"><slot /></a>' },
        },
      },
    })
    expect(missing.text()).toContain('没有找到。可能已经删除，或者地址不对。')
    expect(missing.get('a').text()).toBe('回到任务列表')
    expect(missing.get('a').attributes('href')).toBe('/projects/shop/tasks')
    expect(missing.text()).not.toContain('重试')
    missing.unmount()

    const failed = mount(AsyncState, {
      props: {
        pending: false,
        error: new ApiError(500, 'INTERNAL', 'boom'),
        missingTo: '/projects/shop/tasks',
        missingLabel: '回到任务列表',
      },
      global: { plugins: [i18n] },
    })
    expect(failed.text()).toContain('重试')
    expect(failed.text()).not.toContain('没有找到')
    failed.unmount()

    const listed = mount(AsyncState, {
      props: { pending: false, error: new ApiError(404, 'NOT_FOUND', 'gone') },
      global: { plugins: [i18n] },
    })
    expect(listed.text()).toContain('重试')
    listed.unmount()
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
    expect(wrapper.attributes('aria-busy')).toBe('true')
    expect(wrapper.find('[data-testid="button-pending"]').exists()).toBe(true)
    const label = wrapper.get('.btn-label')
    expect(label.element.className).not.toContain('hidden')
    expect(label.text()).toBe('保存')
    expect(wrapper.attributes('aria-labelledby')).toBe(label.attributes('id'))
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    expect(css).toContain(".btn[aria-busy='true'] .btn-label {\n  visibility: hidden;\n}")
    expect(css).toContain('position: absolute;\n  inset: 0;')
    wrapper.unmount()
  })

  it('submits a form from a button that sits outside it', async () => {
    const form = document.createElement('form')
    form.id = 'outside'
    const input = document.createElement('input')
    input.name = 'title'
    input.value = '退货'
    form.append(input)
    document.body.append(form)
    const submitted = vi.fn((event: Event) => event.preventDefault())
    form.addEventListener('submit', submitted)
    const wrapper = mount(Button, {
      props: { type: 'submit' },
      attrs: { form: 'outside' },
      slots: { default: '登记需求' },
      attachTo: document.body,
    })
    await wrapper.trigger('click')
    expect(submitted).toHaveBeenCalledOnce()
    wrapper.unmount()
    form.remove()
  })
})

describe('experience rules', () => {
  const css = readFileSync(resolve('src/styles/main.css'), 'utf8')

  it('uses the line color as the default border', () => {
    expect(css).toContain('border-color: var(--color-line, currentColor);')
  })

  it('stacks a metric name above its number', () => {
    expect(css).toContain('.metric-label {\n  display: block;')
    expect(css).toContain('.metric-value {\n  display: block;')
    expect(css).toContain('.metric-note {\n  display: block;')
    expect(css).toContain('font-size: var(--text-meta);')
  })

  it('keeps headings and status labels on one line', () => {
    expect(css).toContain('th,\n.status,\n.tag {\n  white-space: nowrap;\n}')
  })

  it('centers toasts below the top bar away from page actions', () => {
    expect(css).toContain('top: calc(56px + 12px);\n  left: 50%;\n  translate: -50% 0;')
  })

  it('sizes filter controls in one wrapping row', () => {
    expect(css).toContain(
      '.filter-bar select {\n  width: auto;\n  min-width: 8rem;\n  max-width: 14rem;\n}',
    )
    expect(css).toContain('width: 15rem;')
  })

  it('keeps toasts above overlays and fills form selects', () => {
    const value = (name: string) => Number(css.match(new RegExp(`${name}:\\s*(\\d+)`))?.[1])
    const overlay = value('--z-overlay')
    const toast = value('--z-toast')
    expect(overlay).toBeLessThan(toast)
    expect(css).not.toContain('--z-dialog:')
    expect(css).toContain('z-index: var(--z-overlay);')
    expect(css).toContain('.sheet-panel {\n  position: fixed;\n  z-index: var(--z-overlay);')
    const formSelect = css.indexOf('form select,\n.overlay-body select,\n.field select {')
    const filterSelect = css.indexOf('.filter-bar select {')
    expect(formSelect).toBeGreaterThan(0)
    expect(filterSelect).toBeGreaterThan(formSelect)
    expect(css).toContain(
      'input:disabled,\ntextarea:disabled,\nselect:disabled {\n  background: var(--color-canvas);\n  color: var(--color-muted);\n  cursor: not-allowed;\n}',
    )
    expect(css).toContain('.overlay-foot > .bg-danger:first-child {\n  margin-right: auto;\n}')
  })
})

describe('overlay focus target', () => {
  it('focuses the first fillable field, skipping a disabled one', async () => {
    stubMotion(false)
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await wrapper.get('[data-testid="open-field"]').trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(document.querySelector('input[name="first"]'))
    wrapper.unmount()
  })

  it('focuses the primary button when a form has no fillable field', async () => {
    stubMotion(false)
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await wrapper.get('[data-testid="open-action"]').trigger('click')
    await nextTick()
    expect(document.activeElement?.textContent).toContain('保存')
    expect(document.activeElement?.className).toContain('bg-primary')
    wrapper.unmount()
  })

  it('focuses close on a read-only layer', async () => {
    stubMotion(false)
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await wrapper.get('[data-testid="open-read"]').trigger('click')
    await nextTick()
    expect(document.activeElement?.getAttribute('aria-label')).toBe('关闭')
    wrapper.unmount()
  })
})

describe('confirm dialog', () => {
  it('focuses cancel, treats escape as cancel, and returns focus', async () => {
    stubMotion(false)
    const opener = document.createElement('button')
    opener.textContent = '关闭版本'
    document.body.append(opener)
    const host = mount(ConfirmHost, { attachTo: document.body, global: { plugins: [i18n] } })
    opener.focus()
    const pending = confirm({
      title: '关闭版本 v1.0？',
      body: '关闭后不能再往这个版本里排需求。',
      action: '关闭',
      danger: true,
    })
    await nextTick()
    await nextTick()
    expect(document.body.textContent).toContain('关闭版本 v1.0？')
    expect(document.body.textContent).toContain('关闭后不能再往这个版本里排需求。')
    expect(document.activeElement).toBe(document.querySelector('[data-testid="confirm-cancel"]'))
    const action = document.querySelector('[data-testid="confirm-action"]')
    expect(action?.className).toContain('bg-danger')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(await pending).toBe(false)
    expect(document.querySelector('[data-layer="confirm"]')).toBeNull()
    expect(document.activeElement).toBe(opener)
    host.unmount()
    opener.remove()
  })

  it('stays above an open sheet, traps focus, and leaves the sheet open on escape', async () => {
    stubMotion(false)
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await wrapper.get('[data-testid="open-sheet"]').trigger('click')
    await nextTick()
    expect(document.querySelector('.sheet-panel')).not.toBeNull()
    const pending = confirm({
      title: '删除部门"研发"？',
      body: '删除后不能恢复。',
      action: '删除',
      danger: true,
    })
    await nextTick()
    await nextTick()
    const cancel = document.querySelector('[data-testid="confirm-cancel"]')
    expect(cancel).not.toBeNull()
    expect(document.activeElement).toBe(cancel)
    const outside = document.createElement('button')
    outside.textContent = '外面'
    document.body.append(outside)
    outside.focus()
    expect(document.activeElement).toBe(cancel)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(await pending).toBe(false)
    expect(document.querySelector('[data-layer="confirm"]')).toBeNull()
    expect(document.querySelector('.sheet-panel')).not.toBeNull()
    wrapper.unmount()
    outside.remove()
  })
})

function vueFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = resolve(dir, entry.name)
    if (entry.isDirectory()) return vueFiles(path)
    return entry.name.endsWith('.vue') ? [path] : []
  })
}

describe('filter labels and confirm titles', () => {
  it('names the dimension on the first option of every list filter', () => {
    const offenders: string[] = []
    for (const file of vueFiles(resolve('src/pages'))) {
      const source = readFileSync(file, 'utf8')
      for (const bar of source.match(/<FilterBar[\s\S]*?<\/FilterBar>/g) ?? []) {
        for (const line of bar.split('\n')) {
          if (!line.includes('value=""') || !line.includes("t('")) continue
          const key = line.match(/t\('([^']+)'\)/)?.[1] ?? ''
          if (!/all[A-Z]|any[A-Z]/.test(key)) offenders.push(`${key} in ${file}`)
        }
      }
    }
    expect(offenders).toEqual([])
    expect(readFileSync(resolve('src/pages/test-run/RunPage.vue'), 'utf8')).toContain(
      "t('test-run.allResult')",
    )
  })

  it('puts the object in each confirm title and drops unused copy', () => {
    const titles: [string, string][] = [
      ['src/pages/org-departments/i18n.ts', '删除部门“{name}”？'],
      ['src/pages/versions/i18n.ts', '关闭版本 {code}？'],
      ['src/pages/review/i18n.ts', '提交对 {code} {phase}关的验收意见？'],
      ['src/pages/review/i18n.ts', '撤回对 {code} {phase}关的验收申请？'],
      ['src/pages/test-run/i18n.ts', '完成测试单“{name}”？'],
      ['src/pages/dependency/i18n.ts', '查看依赖“{dep}”的凭据“{name}”？'],
      ['src/pages/environments/i18n.ts', '查看环境“{env}”的凭据“{name}”？'],
      ['src/pages/project-settings/i18n.ts', '吊销代理“{name}”？'],
      ['src/pages/project-settings/i18n.ts', '关闭刚显示的令牌？'],
      ['src/pages/project-settings/i18n.ts', '关闭刚显示的 Webhook 密钥？'],
      ['src/pages/projects/i18n.ts', '把项目“{name}”改成{status}？'],
    ]
    for (const [file, title] of titles) expect(readFileSync(resolve(file), 'utf8')).toContain(title)
    expect(readFileSync(resolve('src/pages/bug/i18n.ts'), 'utf8')).not.toContain('confirmClose')
    expect(readFileSync(resolve('src/pages/sprint/i18n.ts'), 'utf8')).not.toContain('confirmClose')
    const onboarding = readFileSync(resolve('src/pages/onboarding/i18n.ts'), 'utf8')
    expect(onboarding).toContain("confirmBackfill: 'Record phases'")
    expect(onboarding).not.toContain("confirmBackfill: 'Confirm'")
  })
})

describe('deferred writes', () => {
  it('sends a pending write once when the page hides', () => {
    const commit = vi.fn()
    defer('已取消任务', { commit })
    window.dispatchEvent(new Event('pagehide'))
    window.dispatchEvent(new Event('pagehide'))
    expect(commit).toHaveBeenCalledTimes(1)
    expect(commit).toHaveBeenCalledWith(true)
  })

  it('does not send a write that was undone', async () => {
    const commit = vi.fn()
    defer('已解除阻塞', { commit })
    await toasts.value[0]?.undo?.()
    window.dispatchEvent(new Event('pagehide'))
    expect(commit).not.toHaveBeenCalled()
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
