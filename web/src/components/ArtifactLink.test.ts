import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ArtifactLink from './ArtifactLink.vue'

describe('artifact link', () => {
  it('keeps a short http address and opens it in a new tab', () => {
    const href = 'https://git.example.com/pull/42'
    const link = mount(ArtifactLink, { props: { href } })
    const anchor = link.get('a')
    expect(anchor.attributes('href')).toBe(href)
    expect(anchor.attributes('target')).toBe('_blank')
    expect(anchor.attributes('rel')).toBe('noopener noreferrer')
    expect(anchor.text()).toBe(href)
    expect(anchor.attributes('title')).toBe(href)
  })

  it('shortens a long address to the host and the last two path parts', () => {
    const href = 'https://git.example.com/groups/platform/repo/pull/42'
    const link = mount(ArtifactLink, { props: { href } })
    const anchor = link.get('a')
    expect(anchor.text()).toBe('git.example.com/…/pull/42')
    expect(anchor.attributes('title')).toBe(href)
    expect(anchor.attributes('href')).toBe(href)
    expect(anchor.attributes('target')).toBe('_blank')
  })

  it('leaves a non-http value as text', () => {
    const link = mount(ArtifactLink, { props: { href: 'docs/设计.md' } })
    expect(link.find('a').exists()).toBe(false)
    expect(link.text()).toBe('docs/设计.md')
  })
})
