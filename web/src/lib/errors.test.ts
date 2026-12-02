import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '@/api/client'
import { i18n } from '@/i18n'
import { errorText } from './errors'

function t(key: string, values?: Record<string, unknown>) {
  return String(i18n.global.t(key, values ?? {}))
}

afterEach(() => {
  i18n.global.locale.value = 'zh-CN'
})

describe('errorText', () => {
  it('names the role and phase when the assignee cannot do the work', () => {
    const refused = new ApiError(409, 'ASSIGNEE_CANNOT_WORK', 'ignored', [
      { location: 'name', message: '甲方业务（虚构）' },
      { location: 'role', message: 'business' },
      { location: 'phase', message: 'requirement' },
    ])
    expect(errorText(t, refused)).toBe('甲方业务（虚构）是业务角色，不能做需求阶段的任务')
    i18n.global.locale.value = 'en'
    expect(
      errorText(
        t,
        new ApiError(409, 'ASSIGNEE_CANNOT_WORK', 'ignored', [
          { location: 'name', message: 'Ada' },
          { location: 'role', message: 'business' },
          { location: 'phase', message: 'development' },
        ]),
      ),
    ).toBe('Ada is a Business and cannot do a Development task')
  })

  it('asks for a join choice and names unfinished sprints', () => {
    expect(errorText(t, new ApiError(409, 'JOIN_REQUIRED', 'choose'))).toBe(
      '请选择需求变更或新需求',
    )
    expect(errorText(t, new ApiError(409, 'SPRINTS_UNFINISHED', 'SP-1: 1 tasks, 0 bugs'))).toBe(
      '还有没做完的迭代：SP-1: 1 tasks, 0 bugs',
    )
    expect(
      errorText(t, new ApiError(409, 'VERSION_HAS_UNFINISHED', 'REQ-001 prototype blocked')),
    ).toBe('还有没做完的需求：REQ-001 prototype blocked')
  })
})
