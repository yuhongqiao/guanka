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
    expect(errorText(t, new ApiError(409, 'ASSIGNEE_CANNOT_WORK', '业务|business|prototype'))).toBe(
      '业务的角色是业务，不能完成原型阶段的任务',
    )
    i18n.global.locale.value = 'en'
    expect(
      errorText(t, new ApiError(409, 'ASSIGNEE_CANNOT_WORK', 'Ada|business|development')),
    ).toBe('Ada is a Business and cannot finish a Development task')
  })

  it('asks for a join choice and names unfinished sprints', () => {
    expect(errorText(t, new ApiError(409, 'JOIN_REQUIRED', 'choose'))).toBe(
      '请选择需求变更或新需求',
    )
    expect(errorText(t, new ApiError(409, 'SPRINTS_UNFINISHED', 'SP-1: 1 tasks, 0 bugs'))).toBe(
      '还有没做完的迭代：SP-1: 1 tasks, 0 bugs',
    )
  })
})
