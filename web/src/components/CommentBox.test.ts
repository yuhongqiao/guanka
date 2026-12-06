import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { i18n } from '@/i18n'
import CommentBox from './CommentBox.vue'

describe('comment box', () => {
  it('sends only when there is text, and the button says 发送', async () => {
    const box = mount(CommentBox, {
      props: { label: '评论', inputId: 'comment' },
      global: { plugins: [i18n] },
    })
    const button = box.get('button')
    expect(button.text()).toBe('发送')
    expect((button.element as HTMLButtonElement).disabled).toBe(true)
    expect(box.get('label').text()).toBe('评论')
    expect(box.get('label').classes()).not.toContain('sr-only')
    expect(box.get('textarea').attributes('id')).toBe('comment')

    await box.get('textarea').setValue('   ')
    expect((box.get('button').element as HTMLButtonElement).disabled).toBe(true)
    await box.get('form').trigger('submit')
    expect(box.emitted('send')).toBeUndefined()

    await box.get('textarea').setValue('看过了')
    expect((box.get('button').element as HTMLButtonElement).disabled).toBe(false)
    await box.get('form').trigger('submit')
    expect(box.emitted('send')).toHaveLength(1)
  })

  it('keeps the label for the input when the heading already says it', () => {
    const box = mount(CommentBox, {
      props: { label: '讨论', inputId: 'task-comment', hideLabel: true },
      global: { plugins: [i18n] },
      attachTo: document.body,
    })
    const label = box.get('label')
    expect(label.classes()).toContain('sr-only')
    expect(label.text()).toBe('讨论')
    const input = document.querySelector('#task-comment')
    expect(input).toBeInstanceOf(HTMLTextAreaElement)
    expect((input as HTMLTextAreaElement).labels?.[0]?.textContent).toBe('讨论')
    box.unmount()
  })
})
