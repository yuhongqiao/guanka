import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { i18n } from '@/i18n'
import { PHASES } from '@/lib/phases'

const srcRoot = join(dirname(fileURLToPath(import.meta.url)), '..')

/** Server detail matched in RequestReviewDialog. Same sentence as prototypeLinkRefusal. */
const chineseAllow = [
  {
    file: 'components/RequestReviewDialog.vue',
    text: '原型预览地址会过期',
    why: 'Matches the Chinese validation detail from the server. It is not a label.',
  },
  {
    file: 'pages/tasks/importReason.ts',
    text: '表里是',
    why: 'Matches the Chinese WBS note the server writes on an import preview. It is not a label.',
  },
]

type Rule =
  | { values: readonly string[] }
  | { pairs: readonly (readonly [string, string])[] }
  | { join: readonly string[]; head: string }
  | { fallback: true }

// Values are the codes the page substitutes. They come from the option lists and
// `as const` arrays in those pages, not from the message files.
const requirementActions = ['close', 'reopen', 'delete', 'restore']
const rules: Record<string, Rule> = {
  'notifications.{}': {
    values: [
      'bug.assigned',
      'bug.resolved',
      'bug.verifiable',
      'bug.unpublished',
      'bug.reactivated',
      'requirement.assigned',
      'requirement.submit',
      'requirement.return',
      'requirement.pass',
      'task.assigned',
      'review.requested',
      'review.concluded',
      'blocker.reported',
      'comment.mentioned',
    ],
  },
  'requirements.handoffStatus.{}': {
    values: [
      'pending',
      'testing',
      'returned',
      'retest',
      'verified',
      'accepted',
      'development',
      'ready',
    ],
  },
  'requirements.handoffAction.{}': {
    values: ['assign', 'submit', 'start', 'return', 'pass', 'accept'],
  },
  'requirements.{}': { values: requirementActions },
  'requirements.{}Done': { values: requirementActions },
  'requirements.{}Hint': { values: requirementActions },
  'requirements.{}Empty': { values: ['closed', 'trash'] },
  'phase.{}': { values: PHASES },
  'phaseShort.{}': { values: PHASES },
  'status.{}': {
    values: ['not_started', 'in_progress', 'pending_review', 'passed', 'blocked', 'skipped'],
  },
  'taskStatus.{}': {
    values: ['not_started', 'in_progress', 'pending_review', 'passed', 'cancelled'],
  },
  'project-settings.{}': {
    values: [
      'createUsers',
      'addMembers',
      'editRoles',
      'removeMembers',
      'cancelTasks',
      'closeBugs',
      'person',
      'username',
      'mail',
      'dept',
      'role',
      'outcome',
    ],
  },
  'project-settings.{}Hint': {
    values: ['createUsers', 'addMembers', 'editRoles', 'removeMembers', 'cancelTasks', 'closeBugs'],
  },
  'project-settings.outcomes.{}': {
    values: [
      'onboard',
      'add',
      'member',
      'invalid_email',
      'invalid_username',
      'identity_mismatch',
      'duplicate',
      'invalid_role',
      'disabled',
      'missing',
      'name_mismatch',
      'missing_name',
      'unknown_department',
    ],
  },
  'role.{}': { values: ['manager', 'developer', 'tester', 'product', 'business', 'guest'] },
  'priority.{}': { values: ['low', 'medium', 'high'] },
  'reviewStatus.{}': { values: ['pending', 'passed', 'conditional', 'rejected', 'withdrawn'] },
  'conclusion.{}': { values: ['pass', 'conditional', 'reject', 'pending', 'fail', 'na'] },
  'agentKind.{}': { values: ['claude', 'codex', 'other'] },
  'org-users.{}': { values: ['admin', 'manager', 'user', 'active', 'disabled', 'locked'] },
  'projects.status_{}': { values: ['active', 'paused', 'closed'] },
  'admin-settings.{}': { values: ['general', 'access', 'gates', 'mail', 'oidc', 'signup'] },
  'my.type.{}': { values: ['handoff', 'task', 'bug', 'review', 'case', 'blocker'] },
  'my.step.{}': {
    values: ['active', 'release', 'verify', 'confirm', 'resolved', 'closed', 'open', 'backlog'],
  },
  'my.outcome.{}': {
    values: [
      'bug_resolved',
      'bug_reactivated',
      'bug_closed',
      'task_completed',
      'task_cancelled',
      'requirement_closed',
      'submit',
      'return',
      'pass',
      'accept',
    ],
  },
  'my.{}': {
    values: [
      'todos',
      'done',
      'created',
      'tasks',
      'handoffs',
      'bugs',
      'reviews',
      'cases',
      'blockers',
      'agentTasks',
      'claimable',
    ],
  },
  'nav.{}': {
    values: [
      'board',
      'onboarding',
      'backlog',
      'requirements',
      'versions',
      'plan',
      'sprints',
      'tasks',
      'bugs',
      'cases',
      'runs',
      'reviews',
      'delivery',
      'masterDocs',
      'docs',
      'dependencies',
      'environments',
      'blockers',
      'activity',
      'settings',
    ],
  },
  'bugs.{}': {
    values: [
      'waiting',
      'verifiable',
      'preproduction',
      'published',
      'unpublished',
      'unnecessary',
      'resolver',
      'all',
      'mine',
      'reported',
      'open',
      'verify',
      'environment',
      'steps',
      'expected',
      'actual',
    ],
  },
  'bugs.kindValue.{}': {
    values: ['code', 'design', 'config', 'performance', 'security', 'other'],
  },
  'bugs.severityLevel.{}': { values: ['1', '2', '3', '4'] },
  'bugs.statusValue.{}': { values: ['active', 'resolved', 'closed'] },
  'bugs.resolutionValue.{}': {
    values: ['fixed', 'wontfix', 'duplicate', 'by_design', 'not_repro', 'deferred', 'external'],
  },
  'bug.kindValue.{}': {
    values: ['code', 'design', 'config', 'performance', 'security', 'other'],
  },
  'bug.severityLevel.{}': { values: ['1', '2', '3', '4'] },
  'bug.statusValue.{}': { values: ['active', 'resolved', 'closed'] },
  'bug.resolutionValue.{}': {
    values: ['fixed', 'wontfix', 'duplicate', 'by_design', 'not_repro', 'deferred', 'external'],
  },
  'dependencies.kindValue.{}': {
    values: ['payment', 'invoice', 'hardware', 'system', 'data', 'other'],
  },
  'dependencies.statusValue.{}': {
    values: ['waiting', 'received', 'developing', 'integrating', 'done', 'wont'],
  },
  'cases.kindValue.{}': { values: ['functional', 'api', 'performance', 'security', 'other'] },
  'case.kindValue.{}': { values: ['functional', 'api', 'performance', 'security', 'other'] },
  'cases.result.{}': { values: ['pass', 'fail', 'blocked', 'skipped'] },
  'case.resultValue.{}': { values: ['pass', 'fail', 'blocked', 'skipped', 'pending'] },
  'case.statusValue.{}': { values: ['active', 'obsolete'] },
  'master-docs.kind.{}': { values: ['requirements', 'prototype', 'design', 'test_plan'] },
  'master-docs.tab.{}': { values: ['requirements', 'prototype', 'design', 'test_plan', 'testing'] },
  'master-docs.change.{}': { values: ['added', 'removed', 'changed'] },
  'requirement.{}': { values: ['supplement', 'change'] },
  'requirement.source{}{}': {
    join: [
      'contract',
      'meeting',
      'chat',
      'email',
      'verbal',
      'other',
      'import',
      'internal',
      'customer',
      'testing',
      'wechat',
    ],
    head: 'requirement.source',
  },
  'environments.{}.{}': {
    pairs: [
      ['kinds', 'password'],
      ['kinds', 'certificate'],
      ['kinds', 'key'],
      ['secretPurposes', 'test'],
      ['secretPurposes', 'production'],
    ],
  },
  'environments.results.{}': { values: ['success', 'failed', 'rolled_back'] },
  'test-run.resultValue.{}': { values: ['pass', 'fail', 'blocked', 'skipped'] },
  'test-run.severityLevel.{}': { values: ['1', '2', '3', '4'] },
  'test-run.statusValue.{}': { values: ['not_started', 'in_progress', 'completed'] },
  'test-runs.statusValue.{}': { values: ['not_started', 'in_progress', 'completed'] },
  'reviews.sort_{}': { values: ['created', 'version', 'phase', 'applicant', 'status'] },
  'sprints.{}': { values: ['planning', 'active', 'closed'] },
  'sprint.bug.{}': { values: ['active', 'resolved', 'closed'] },
  'errors.scope_{}': { values: ['task_unfinished', 'phase_not_in_progress', 'mixed_version'] },
  'errors.{}': { fallback: true },
  'tasks.reasons.{}': { fallback: true },
  'activity.verbs.{}': { fallback: true },
  'versions.{}': { fallback: true },
  'bug.action.{}': { fallback: true },
  'docs.rules.{}': { fallback: true },
  '{}_only': { fallback: true },
  '{}_phase': { fallback: true },
  '{}_{}': { fallback: true },
  '{}_{}_plain': { fallback: true },
}

function walk(dir: string, out: string[] = []) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) walk(path, out)
    else if (name.endsWith('.vue') || name.endsWith('.ts')) out.push(path)
  }
  return out
}

function skipped(path: string) {
  const rel = relative(srcRoot, path)
  return (
    rel.endsWith('.test.ts') ||
    rel.endsWith('/i18n.ts') ||
    rel === 'i18n/common.ts' ||
    rel.startsWith('i18n/')
  )
}

function strip(source: string) {
  return source
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/(^|[^:])\/\/.*$/gm, '$1')
}

function hasKey(locale: 'zh-CN' | 'en', key: string) {
  const parts = key.split('.')
  let node: unknown = i18n.global.getLocaleMessage(locale)
  for (const part of parts) {
    if (typeof node !== 'object' || node === null || !(part in node)) return false
    node = (node as Record<string, unknown>)[part]
  }
  return typeof node === 'string'
}

function patternOf(template: string) {
  return template.replace(/\$\{[^}]*\}/g, '{}')
}

function expand(pattern: string, rule: Rule): string[] {
  if ('fallback' in rule) return []
  if ('values' in rule) {
    return rule.values.map((value) => pattern.replace('{}', value))
  }
  if ('pairs' in rule) {
    return rule.pairs.map(([a, b]) => {
      let left = pattern
      left = left.replace('{}', a)
      return left.replace('{}', b)
    })
  }
  return rule.join.map((word) => rule.head + word[0]!.toUpperCase() + word.slice(1))
}

function sources() {
  return walk(srcRoot)
    .filter((path) => !skipped(path))
    .map((path) => ({ rel: relative(srcRoot, path), text: strip(readFileSync(path, 'utf8')) }))
}

describe('copy', () => {
  const files = sources()

  it('resolves every static message key in Chinese and English', () => {
    const missing: string[] = []
    for (const file of files) {
      for (const match of file.text.matchAll(/(?:\$t|\bt)\(\s*'((?:\\'|[^'])*)'/g)) {
        const key = match[1] ?? ''
        if (!key) continue
        if (!hasKey('zh-CN', key) || !hasKey('en', key)) missing.push(`${file.rel} ${key}`)
      }
      for (const match of file.text.matchAll(/(?:\$t|\bt)\(\s*"((?:\\"|[^"])*)"/g)) {
        const key = match[1] ?? ''
        if (!key) continue
        if (!hasKey('zh-CN', key) || !hasKey('en', key)) missing.push(`${file.rel} ${key}`)
      }
      for (const match of file.text.matchAll(/(?:\$t|\bt)\(\s*`([^`$]+)`/g)) {
        const key = match[1] ?? ''
        if (!key || key.includes('${')) continue
        if (!hasKey('zh-CN', key) || !hasKey('en', key)) missing.push(`${file.rel} ${key}`)
      }
    }
    expect(missing).toEqual([])
  })

  it('resolves every composed message key for the values the page can pass', () => {
    const unknown: string[] = []
    const missing: string[] = []
    const unguarded: string[] = []
    for (const file of files) {
      for (const match of file.text.matchAll(
        /(?:\$t|\bt|\bte)\(\s*`([^`]*\$\{[^`]*)`|`((?:[a-z][a-z0-9-]*\.)+[a-z0-9-]*\$\{[^`]*)`/g,
      )) {
        const template = match[1] || match[2] || ''
        if (!template || template.includes('/')) continue
        const pattern = patternOf(template)
        const rule = rules[pattern]
        if (!rule) {
          unknown.push(`${file.rel} ${pattern}`)
          continue
        }
        if ('fallback' in rule) {
          const at = match.index ?? 0
          const around = file.text.slice(Math.max(0, at - 1200), at + template.length + 1200)
          if (!/te\(/.test(around) && !/===/.test(around) && !/!==/.test(around)) {
            unguarded.push(`${file.rel} ${pattern}`)
          }
          continue
        }
        for (const key of expand(pattern, rule)) {
          if (!hasKey('zh-CN', key) || !hasKey('en', key)) missing.push(`${pattern} → ${key}`)
        }
      }
    }
    const arrays = fullKeyArrays(files)
    for (const key of arrays) {
      if (!hasKey('zh-CN', key) || !hasKey('en', key)) missing.push(`array ${key}`)
    }
    expect(unknown).toEqual([])
    expect(unguarded).toEqual([])
    expect([...new Set(missing)]).toEqual([])
  })

  it('keeps Chinese copy in the message files', () => {
    const stray: string[] = []
    for (const file of files) {
      const lines = file.text.split('\n')
      lines.forEach((line, index) => {
        if (!/[\u4e00-\u9fff]/.test(line)) return
        const allowed = chineseAllow.some(
          (item) => file.rel === item.file && line.includes(item.text),
        )
        if (!allowed) stray.push(`${file.rel}:${index + 1}: ${line.trim()}`)
      })
    }
    expect(stray).toEqual([])
    for (const item of chineseAllow) expect(item.why.length).toBeGreaterThan(10)
  })
})

function fullKeyArrays(files: { rel: string; text: string }[]) {
  const keys: string[] = []
  for (const file of files) {
    for (const match of file.text.matchAll(
      /(?:const|let)\s+(\w+)\s*=\s*\[([\s\S]*?)\]\s*as const/g,
    )) {
      const name = match[1] ?? ''
      const body = match[2] ?? ''
      const items = [...body.matchAll(/'([^']+)'/g)].map((item) => item[1] ?? '')
      if (items.length === 0 || items.some((item) => !/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(item))) {
        continue
      }
      if (
        !new RegExp(`\\bt\\(\\s*${name}\\b`).test(file.text) &&
        !file.text.includes(`in ${name}`)
      ) {
        continue
      }
      keys.push(...items)
    }
  }
  return keys
}
