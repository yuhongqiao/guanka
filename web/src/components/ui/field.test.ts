import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import Input from './input.vue'
import Select from './select.vue'
import Textarea from './textarea.vue'

describe('invalid fields', () => {
  it('uses the danger border when aria-invalid is true', () => {
    const input = mount(Input, { attrs: { 'aria-invalid': 'true' } })
    expect(input.get('input').classes()).toContain('border-danger')
    expect(input.get('input').classes()).toContain('focus:border-danger')

    const area = mount(Textarea, { attrs: { 'aria-invalid': 'true' } })
    expect(area.get('textarea').classes()).toContain('border-danger')
    expect(area.get('textarea').classes()).toContain('focus:border-danger')

    const select = mount(Select, {
      attrs: { 'aria-invalid': 'true' },
      slots: { default: '<option value="a">甲</option>' },
    })
    expect(select.get('select').classes()).toContain('border-danger')
    expect(select.get('select').classes()).toContain('focus:border-danger')
  })

  it('keeps the ordinary border when the field is valid', () => {
    const input = mount(Input)
    expect(input.get('input').classes()).toContain('border-line')
    expect(input.get('input').classes()).toContain('focus:border-primary')
    expect(input.get('input').classes()).not.toContain('border-danger')
  })
})
