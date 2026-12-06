import { describe, expect, it } from 'vitest'
import { baselineDocsLine } from './baseline'

const label = (kind: string) =>
  ({
    requirements: 'Requirements',
    prototype: 'Prototype',
    design: 'Design',
    test_plan: 'Test plan',
  })[kind] ?? kind

describe('baselineDocsLine', () => {
  it('names the four master documents and dashes a missing version', () => {
    expect(
      baselineDocsLine(
        [
          { kind: 'prototype', version: 1 },
          { kind: 'design', version: 1 },
          { kind: 'requirements', version: 0 },
        ],
        label,
      ),
    ).toBe('Requirements — · Prototype v1 · Design v1 · Test plan —')
    expect(baselineDocsLine(undefined, label)).toBe(
      'Requirements — · Prototype — · Design — · Test plan —',
    )
  })
})
