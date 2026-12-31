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
  it('shows cancellation and verification reasons when recorded', () => {
    expect(activityPhrase('task.cancelled', 'v1/T1', t, te, { reason: '重复任务' })).toBe(
      '取消了 v1/T1 · 重复任务',
    )
    expect(activityPhrase('bug.closed', 'BUG-1', t, te, { reason: '复测通过' })).toBe(
      '关闭了缺陷 BUG-1 · 复测通过',
    )
    expect(activityPhrase('bug.closed', 'BUG-1', t, te)).toBe('关闭了缺陷 BUG-1')
  })

  it('appends why a requirement left a plan', () => {
    const reason = 'REQ-001 的 2 个任务移出了 v1.0 的进度计划'
    expect(activityPhrase('requirement.moved', 'REQ-001', t, te, { reason })).toBe(
      `移动了 REQ-001。${reason}`,
    )
    expect(activityPhrase('requirement.moved', 'REQ-001', t, te)).toBe('移动了 REQ-001')
  })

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

  it('shows phase, document kind, status, and role instead of the stored key', () => {
    expect(activityPhrase('phase_config.updated', 'requirement', t, te)).toBe(
      '改了需求关的阶段配置',
    )
    expect(activityPhrase('master_doc.submitted', 'requirements v1', t, te)).toBe(
      '提交了主文档 需求说明 v1',
    )
    expect(activityPhrase('master_doc.submitted', 'test_plan v2', t, te)).toBe(
      '提交了主文档 测试方案 v2',
    )
    expect(activityPhrase('project.status_changed', 'paused', t, te)).toBe('把项目改成 已暂停')
    expect(activityPhrase('setting.updated', 'gates', t, te)).toBe('更新了设置 默认过闸标准')
    expect(activityPhrase('member.updated', 'developer', t, te)).toBe('改了成员 开发')
    expect(activityPhrase('member.added', '林夏', t, te)).toBe('加入了成员 林夏')
    expect(activityPhrase('member.added', 'qa@example.com', t, te)).toBe(
      '加入了成员 qa@example.com',
    )

    i18n.global.locale.value = 'en'
    expect(activityPhrase('phase_config.updated', 'requirement', t, te)).toBe(
      'updated the Requirements gate setup',
    )
    expect(activityPhrase('master_doc.submitted', 'prototype v3', t, te)).toBe(
      'submitted master document Prototype v3',
    )
    expect(activityPhrase('master_doc.submitted', 'design v1', t, te)).toBe(
      'submitted master document Design v1',
    )
    expect(activityPhrase('project.status_changed', 'closed', t, te)).toBe(
      'set the project to Closed',
    )
    expect(activityPhrase('setting.updated', 'mail', t, te)).toBe('updated settings Mail')
    expect(activityPhrase('member.updated', 'tester', t, te)).toBe('updated member Tester')
  })

  it('says a repository sync failed with the same sentence as the settings page', () => {
    expect(activityPhrase('repo.synced', 'points-mini', t, te)).toBe('同步了仓库 points-mini')
    expect(activityPhrase('repo.synced', 'points-mini', t, te, { ok: true })).toBe(
      '同步了仓库 points-mini',
    )
    const failed = activityPhrase('repo.synced', 'points-mini', t, te, {
      ok: false,
      reason: 'not_found',
    })
    expect(failed).toBe('同步仓库 points-mini 失败，找不到仓库或分支：检查地址和分支名')
    expect(failed).not.toContain('auth')
    expect(failed).not.toContain('not_found')
    expect(activityPhrase('repo.synced', 'points-mini', t, te, { ok: false, reason: 'auth' })).toBe(
      '同步仓库 points-mini 失败，认证失败：检查凭据，或者确认它对这个仓库有读权限',
    )
    expect(activityPhrase('repo.synced', 'points-mini', t, te, { ok: false })).toBe(
      '同步仓库 points-mini 失败',
    )
    expect(activityPhrase('repo.synced', 'points-mini', t, te, { ok: false, reason: 'nope' })).toBe(
      '同步仓库 points-mini 失败',
    )

    i18n.global.locale.value = 'en'
    expect(activityPhrase('repo.synced', 'points-mini', t, te)).toBe(
      'synced the repository points-mini',
    )
    const network = activityPhrase('repo.synced', 'points-mini', t, te, {
      ok: false,
      reason: 'network',
    })
    expect(network).toBe(
      'could not sync the repository points-mini: Could not connect. Check the address, the network, or the certificate.',
    )
    expect(network).not.toContain('not_found')
    expect(network).not.toContain('(network)')
    expect(
      activityPhrase('repo.synced', 'points-mini', t, te, { ok: false, reason: 'not_found' }),
    ).toBe(
      'could not sync the repository points-mini: The repository or branch was not found. Check the address and the branch name.',
    )
    expect(activityPhrase('repo.synced', 'points-mini', t, te, { ok: false })).toBe(
      'could not sync the repository points-mini',
    )
  })
})
