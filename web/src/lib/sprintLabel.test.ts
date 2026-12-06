import { describe, expect, it } from 'vitest'
import { sameSprintName, sprintCodeAndName, sprintWithVersion } from './sprintLabel'

describe('sprint labels', () => {
  it('writes the code once when the name is the same, and both when they differ', () => {
    expect(sameSprintName('S3', 'S3')).toBe(true)
    expect(sameSprintName('S3', ' S3 ')).toBe(true)
    expect(sameSprintName('S3', '第三周')).toBe(false)
    expect(sameSprintName('S3', '')).toBe(false)

    expect(sprintCodeAndName('S3', 'S3')).toBe('S3')
    expect(sprintCodeAndName('S1', '第一周')).toBe('S1 第一周')
    expect(sprintWithVersion('v1.1', 'S3', 'S3')).toBe('v1.1 S3')
    expect(sprintWithVersion('v1.0', 'S1', '第一周')).toBe('v1.0 S1 第一周')
    expect(sprintWithVersion('', 'S3', 'S3')).toBe('S3')
  })
})
