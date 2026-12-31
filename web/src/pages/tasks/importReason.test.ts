import { describe, expect, it } from 'vitest'
import { i18n } from '@/i18n'
import { importReason, sheetCode } from './importReason'

const t = (key: string, values?: Record<string, unknown>) =>
  String(i18n.global.t(key, values ?? {}))

describe('import reasons', () => {
  it('translates codes and the sentences the server writes', () => {
    expect(importReason(t, 'unknown_requirement')).toBe('需求不存在')
    expect(importReason(t, 'duplicate_wbs')).toBe('WBS 编号重复')
    expect(importReason(t, 'bad_predecessor')).toBe('前置写得不对')
    expect(importReason(t, 'wrong_version')).toBe('前置不在这个版本')
    expect(importReason(t, 'unknown predecessor 2.9 in v1')).toBe('找不到前置 2.9')
    expect(importReason(t, 'a task cannot depend on itself: 1.1')).toBe('任务不能把自己当前置：1.1')
    expect(importReason(t, 'a predecessor is listed twice: 1.1')).toBe('前置重复了：1.1')
    expect(importReason(t, 'start 2026-12-11 needs a due date')).toBe(
      '开始日期要和截止日期一起写，而且不能晚于截止日期',
    )
    expect(
      importReason(t, 'a start date needs a due date, and it cannot be after the due date'),
    ).toBe('开始日期要和截止日期一起写，而且不能晚于截止日期')
    expect(importReason(t, '1.1 → 1.2 → 1.1')).toBe('这些前置成环了：1.1 → 1.2 → 1.1')
    expect(importReason(t, 'something_else')).toBe('这一行不能导入')
    expect(
      importReason(
        t,
        'phase prototype of v1.0 is skipped and takes no new tasks; phases that still take new tasks: requirement, design, development, testing, release',
      ),
    ).toBe('v1.0 的原型阶段已跳过，不能再加任务。还能加任务的阶段：需求、方案、开发、测试、上线')
    expect(
      importReason(
        t,
        'phase development of REQ-001 in v1.0 is passed and takes no new tasks; phases that still take new tasks: none',
      ),
    ).toBe('v1.0 的需求 REQ-001 的开发阶段已通过，不能再加任务。还能加任务的阶段：没有')
  })

  it('reads the sheet WBS out of the server note', () => {
    expect(sheetCode('表里是 2.1，导入后是 3.1')).toBe('2.1')
    expect(sheetCode('表里是 2.1，导入后没有 WBS 编号')).toBe('2.1')
    expect(sheetCode('')).toBe('')
  })
})
