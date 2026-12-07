import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '@/api/client'
import { i18n } from '@/i18n'
import { errorText, fieldReason, noApproverView, plainError, reviewFailure } from './errors'

function t(key: string, values?: Record<string, unknown>) {
  return String(i18n.global.t(key, values ?? {}))
}

const opts = { phase: 'requirement', canManage: true, project: 'shop', locale: 'zh-CN' }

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
    expect(errorText(t, new ApiError(409, 'PLAN_CYCLE', '2.3 → 2.2 → 2.3'))).toBe(
      '这些前置成环了：2.3 → 2.2 → 2.3',
    )
    i18n.global.locale.value = 'en'
    expect(errorText(t, new ApiError(409, 'PLAN_CYCLE', '2.3 → 2.2 → 2.3'))).toBe(
      'These predecessors form a cycle: 2.3 → 2.2 → 2.3',
    )
  })
})

describe('plain validation', () => {
  const wrong = new ApiError(422, 'VALIDATION_FAILED', 'check the fields', [
    { location: 'body.oldPassword', message: 'the current password is wrong' },
  ])

  it('keeps the highlighted sentence for a form that marks fields', () => {
    expect(errorText(t, wrong)).toBe('请检查标出的内容')
    expect(fieldReason(t, wrong, 'body.oldPassword')).toBe('当前密码不对')
    expect(fieldReason(t, wrong, 'body.password')).toBe('')
  })

  it('translates a password shorter than 8 characters', () => {
    const short = new ApiError(422, 'VALIDATION_FAILED', 'validation failed', [
      { location: 'body.password', message: 'use at least 8 characters' },
    ])
    expect(fieldReason(t, short, 'body.password')).toBe('密码至少 8 位')
    expect(plainError(t, short)).toBe('密码至少 8 位')
    i18n.global.locale.value = 'en'
    expect(fieldReason(t, short, 'body.password')).toBe('Use at least 8 characters')
    expect(plainError(t, short)).toBe('Use at least 8 characters')
  })

  it('does not mention highlighted fields when nothing is marked', () => {
    expect(plainError(t, wrong)).toBe('当前密码不对')
    expect(plainError(t, wrong)).not.toContain('标出的')
    expect(plainError(t, new ApiError(422, 'VALIDATION_FAILED', 'bad code'))).toBe(
      '提交的内容没通过检查，请核对后再提交',
    )
    expect(plainError(t, new ApiError(422, 'VALIDATION_FAILED', 'bad code'))).not.toContain(
      '标出的',
    )
    expect(plainError(t, new ApiError(409, 'JOIN_REQUIRED', 'choose'))).toBe(
      '请选择需求变更或新需求',
    )

    i18n.global.locale.value = 'en'
    expect(plainError(t, wrong)).toBe('The current password is wrong')
    expect(plainError(t, new ApiError(422, 'VALIDATION_FAILED', 'bad code'))).toBe(
      'This did not pass the check. Look it over and submit again',
    )
    expect(fieldReason(t, wrong, 'body.oldPassword')).toBe('The current password is wrong')
  })
})

describe('review request failures', () => {
  it('tells a manager to set up the phase and tells everyone else to ask', () => {
    const manager = noApproverView(t, opts)
    expect(manager.text).toBe('需求关还没有验收人。')
    expect(manager.linkLabel).toBe('去阶段配置')
    expect(manager.linkTo).toBe('/projects/shop/settings?tab=phases')

    const other = noApproverView(t, { ...opts, canManage: false, phase: 'testing' })
    expect(other.text).toBe('测试关还没有验收人。请项目经理先配验收人。')
    expect(other.linkLabel).toBe('')
    expect(other.linkTo).toBe('')

    i18n.global.locale.value = 'en'
    const english = noApproverView(t, { ...opts, canManage: false })
    expect(english.text).toBe(
      'The Requirements gate has no approver yet. Ask a project manager to add one.',
    )
    expect(english.linkTo).toBe('')
  })

  it('names unfinished tasks, a phase that is not in progress, and a mixed version', () => {
    const err = new ApiError(409, 'REVIEW_SCOPE_NOT_READY', 'not ready', [
      { location: 'REQ-001/T2', message: 'task_unfinished' },
      { location: 'REQ-002/T1', message: 'task_unfinished' },
      { location: 'REQ-003', message: 'phase_not_in_progress' },
      { location: 'REQ-003', message: 'mixed_version' },
    ])
    expect(reviewFailure(t, err, opts)?.text).toBe(
      '还有任务没完成或取消：REQ-001/T2、REQ-002/T1。这些需求的需求阶段不在进行中：REQ-003。勾选的需求不在同一个版本：REQ-003。',
    )
    expect(
      reviewFailure(t, new ApiError(409, 'REVIEW_SCOPE_NOT_READY', 'not ready'), opts)?.text,
    ).toBe('这些需求还不能一起申请验收')

    i18n.global.locale.value = 'en'
    expect(reviewFailure(t, err, { ...opts, locale: 'en' })?.text).toBe(
      'These tasks are not finished or cancelled: REQ-001/T2, REQ-002/T1. These requirements are not in progress at the Requirements gate: REQ-003. The selected requirements are not in the same version: REQ-003.',
    )
  })
})
