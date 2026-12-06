import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import ConfirmHost from '@/components/ConfirmHost.vue'
import Dialog from '@/components/ui/dialog.vue'
import Sheet from '@/components/ui/sheet.vue'
import { i18n } from '@/i18n'
import { confirm } from '@/lib/confirm'
import { OVERLAY_Z_BASE, OVERLAY_Z_STEP, resetOverlayStack } from '@/lib/overlay-stack'
import { overlayPanel } from '@/test/mount'

const Host = defineComponent({
  components: { AppDialog: Dialog, AppSheet: Sheet, ConfirmHost },
  setup() {
    const sheet = ref(false)
    const dialog = ref(false)
    const draft = ref('收银上线')
    return { sheet, dialog, draft }
  },
  template: `
    <button type="button" data-testid="open-sheet" @click="sheet = true">编辑</button>
    <button type="button" data-testid="open-dialog" @click="dialog = true">关闭</button>
    <AppSheet :open="sheet" title="编辑版本" @close="sheet = false">
      <input data-testid="draft" v-model="draft" />
    </AppSheet>
    <AppDialog :open="dialog" title="关闭版本" @close="dialog = false">
      <input data-testid="note" />
    </AppDialog>
    <ConfirmHost />
  `,
})

function level(label: string) {
  const panel = overlayPanel(document, label)
  return { panel, order: Number(panel.dataset.overlayOrder), z: Number(panel.style.zIndex) }
}

function mask(order: number) {
  const node = [...document.querySelectorAll<HTMLElement>('.overlay-mask')].find(
    (item) => Number(item.dataset.overlayOrder) === order,
  )
  if (!node) throw new Error(`missing mask ${order}`)
  return node
}

async function openSheet(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="open-sheet"]').trigger('click')
  await nextTick()
}

async function openDialog(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="open-dialog"]').trigger('click')
  await nextTick()
}

function escape() {
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
}

afterEach(() => {
  resetOverlayStack()
  document.body.replaceChildren()
})

describe('overlay stack', () => {
  it('puts the layer opened last above the one opened first', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await openSheet(wrapper)
    await wrapper.get('[data-testid="draft"]').setValue('改过的范围')
    await openDialog(wrapper)
    const sheet = level('编辑版本')
    const dialog = level('关闭版本')
    expect(dialog.order).toBeGreaterThan(sheet.order)
    expect(dialog.z).toBeGreaterThan(sheet.z)
    const note = dialog.panel.querySelector('input')
    if (!(note instanceof HTMLInputElement)) throw new Error('missing note')
    await wrapper.get('[data-testid="note"]').setValue('写在上层')
    expect(note.value).toBe('写在上层')

    escape()
    await nextTick()
    expect(document.querySelector('[aria-label="关闭版本"]')).toBeNull()
    expect(document.querySelector('[aria-label="编辑版本"]')).not.toBeNull()
    expect((document.querySelector('[data-testid="draft"]') as HTMLInputElement).value).toBe(
      '改过的范围',
    )

    escape()
    await nextTick()
    expect(document.querySelector('[aria-label="编辑版本"]')).toBeNull()
    wrapper.unmount()
  })

  it('puts a sheet opened after a dialog above that dialog', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await openDialog(wrapper)
    await openSheet(wrapper)
    const dialog = level('关闭版本')
    const sheet = level('编辑版本')
    expect(sheet.order).toBeGreaterThan(dialog.order)
    expect(sheet.z).toBeGreaterThan(dialog.z)
    wrapper.unmount()
  })

  it('closes only the top mask, and a later click does not close the drawer', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await openSheet(wrapper)
    await wrapper.get('[data-testid="draft"]').setValue('改过的范围')
    await openDialog(wrapper)
    const dialog = level('关闭版本')
    mask(dialog.order).dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
    )
    await nextTick()
    expect(document.querySelector('[aria-label="关闭版本"]')).toBeNull()
    const sheet = level('编辑版本')
    expect((document.querySelector('[data-testid="draft"]') as HTMLInputElement).value).toBe(
      '改过的范围',
    )
    mask(sheet.order).dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()
    expect(document.querySelector('[aria-label="编辑版本"]')).not.toBeNull()
    expect((document.querySelector('[data-testid="draft"]') as HTMLInputElement).value).toBe(
      '改过的范围',
    )
    wrapper.unmount()
  })

  it('puts a confirm opened from a sheet above it, under the toast', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await openSheet(wrapper)
    const pending = confirm({
      title: '删除部门"研发"？',
      body: '删除后不能恢复。',
      action: '删除',
      danger: true,
    })
    await nextTick()
    const sheet = level('编辑版本')
    const confirmLayer = level('删除部门"研发"？')
    expect(confirmLayer.order).toBeGreaterThan(sheet.order)
    expect(confirmLayer.z).toBeGreaterThan(sheet.z)
    const toast = Number(
      readFileSync(resolve('src/styles/main.css'), 'utf8').match(/--z-toast:\s*(\d+)/)?.[1],
    )
    expect(toast).toBeGreaterThan(confirmLayer.z)
    escape()
    await nextTick()
    expect(await pending).toBe(false)
    expect(document.querySelector('[data-layer="confirm"]')).toBeNull()
    expect(document.querySelector('[aria-label="编辑版本"]')).not.toBeNull()
    wrapper.unmount()
  })

  it('keeps a reopened confirm on the second layer, under the toast', async () => {
    const wrapper = mount(Host, { attachTo: document.body, global: { plugins: [i18n] } })
    await openSheet(wrapper)
    const sheet = level('编辑版本')
    const toast = Number(
      readFileSync(resolve('src/styles/main.css'), 'utf8').match(/--z-toast:\s*(\d+)/)?.[1],
    )
    for (let i = 0; i < 20; i++) {
      const pending = confirm({
        title: '删除部门"研发"？',
        body: '删除后不能恢复。',
        action: '删除',
        danger: true,
      })
      await nextTick()
      const confirmLayer = level('删除部门"研发"？')
      expect(confirmLayer.order).toBe(sheet.order + 1)
      expect(confirmLayer.z).toBe(sheet.z + OVERLAY_Z_STEP)
      expect(confirmLayer.z).toBeLessThan(toast)
      escape()
      await nextTick()
      expect(await pending).toBe(false)
      expect(document.querySelector('[data-layer="confirm"]')).toBeNull()
    }
    expect(sheet.z).toBe(OVERLAY_Z_BASE)
    escape()
    await nextTick()
    expect(document.querySelector('[aria-label="编辑版本"]')).toBeNull()
    await openDialog(wrapper)
    const dialog = level('关闭版本')
    expect(dialog.order).toBe(1)
    expect(dialog.z).toBe(OVERLAY_Z_BASE)
    wrapper.unmount()
  })
})
