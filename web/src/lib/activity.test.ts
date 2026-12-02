import { afterEach, describe, expect, it } from 'vitest'
import { i18n } from '@/i18n'
import { activityPhrase } from './activity'

function t(key: string, values?: Record<string, unknown>) {
  return String(i18n.global.t(key, values ?? {}))
}

function te(key: string) {
  return i18n.global.te(key)
}

afterEach(() => {
  i18n.global.locale.value = 'zh-CN'
})

describe('activityPhrase', () => {
  it('spells out a vote, a request, a withdrawal and a skip', () => {
    const gate = 'v1.1 上线关验收'
    expect(activityPhrase('review.voted', gate, t, te, { conclusion: 'pass' })).toBe(
      `投票通过了 ${gate}`,
    )
    expect(
      activityPhrase('review.voted', gate, t, te, { conclusion: 'reject', comment: '还没测' }),
    ).toBe('投了不通过：还没测')
    expect(
      activityPhrase('review.voted', gate, t, te, {
        conclusion: 'conditional',
        comment: '先修小票',
      }),
    ).toBe('投了有条件通过：先修小票')
    expect(activityPhrase('review.requested', 'v1.1 测试关验收', t, te, { count: 11 })).toBe(
      '申请了 v1.1 测试关验收（11 条需求）',
    )
    expect(activityPhrase('review.withdrawn', 'v1.1 测试关验收', t, te)).toBe(
      '撤回了 v1.1 测试关验收',
    )
    expect(activityPhrase('review.concluded', 'v1.1 测试关验收', t, te, { status: 'passed' })).toBe(
      'v1.1 测试关验收通过',
    )
    expect(
      activityPhrase('phase.skipped', 'REQ-021', t, te, { phase: 'prototype', reason: '先不做' }),
    ).toBe('跳过了 REQ-021 原型阶段：先不做')
    expect(activityPhrase('phase.passed', 'REQ-017', t, te, { phase: 'testing' })).toBe(
      'REQ-017 测试关通过了',
    )

    i18n.global.locale.value = 'en'
    expect(activityPhrase('review.voted', gate, t, te, { conclusion: 'pass' })).toBe(
      `voted to pass ${gate}`,
    )
    expect(
      activityPhrase('review.voted', gate, t, te, { conclusion: 'reject', comment: 'not yet' }),
    ).toBe('voted to reject: not yet')
    expect(
      activityPhrase('phase.skipped', 'REQ-021', t, te, { phase: 'prototype', reason: 'later' }),
    ).toBe('skipped the Prototype phase of REQ-021: later')
    expect(activityPhrase('phase.passed', 'REQ-017', t, te, { phase: 'testing' })).toBe(
      'REQ-017 passed the Testing gate',
    )
  })
})
