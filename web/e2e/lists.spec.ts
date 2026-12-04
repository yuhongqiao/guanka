import type { Page } from '@playwright/test'
import { adminEmail, adminName, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, login, projectCode, runId } from './support'

function longText(seed: string, length: number) {
  const unit = `${seed}结账差额是虚构说明`
  let text = ''
  while (text.length < length) text += unit
  return text.slice(0, length)
}

async function post(page: Page, path: string, data: unknown) {
  const response = await page.request.post(path, { data })
  if (!response.ok()) expect(response.ok(), await response.text()).toBeTruthy()
  return response
}

async function useLocale(page: Page, locale: 'en' | 'zh-CN') {
  const nav = locale === 'en' ? 'Main' : '主导航'
  if (await page.getByRole('navigation', { name: nav }).isVisible()) return
  await page.getByRole('button', { name: adminName, exact: true }).click()
  const next = locale === 'en' ? '语言 · English' : 'Language · 中文'
  await page.getByRole('button', { name: next, exact: true }).click()
  await expect(page.getByRole('navigation', { name: nav })).toBeVisible()
  await page.getByRole('heading', { level: 1 }).first().click()
  await expect(page.locator('details.menu[open]')).toHaveCount(0)
}

async function fit(page: Page, path: string) {
  await page.goto(path)
  await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
  // The kind filter's options are in the page text before the rows arrive.
  // Wait out the request, then the real loading label (it ends with an ellipsis).
  await page.waitForLoadState('networkidle')
  await expect(page.getByText('加载中…', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Loading…', { exact: true })).toHaveCount(0)
  const report = await page.evaluate(() => {
    const problems: string[] = []
    if (document.documentElement.scrollWidth > window.innerWidth) {
      problems.push(`width ${document.documentElement.scrollWidth}`)
    }
    function lineRects(node: Node) {
      const range = document.createRange()
      range.selectNodeContents(node)
      const list = range.getClientRects()
      const rects: DOMRect[] = []
      for (let i = 0; i < list.length; i += 1) {
        const rect = list.item(i)
        if (rect) rects.push(rect)
      }
      return rects
    }
    const nodes = document.querySelectorAll('td, th')
    for (let i = 0; i < nodes.length; i += 1) {
      const cell = nodes.item(i)
      if (!cell) continue
      const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT)
      let node = walker.nextNode()
      while (node) {
        const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim()
        const parent = node.parentElement
        if (text.length >= 1 && text.length <= 12 && parent && !parent.closest('.sr-only')) {
          const rects = lineRects(node)
          if (rects.length > 1) problems.push(`wrap ${text}`)
          const rect = rects[0]
          if (rect && (rect.right > window.innerWidth + 1 || rect.left < -1)) {
            problems.push(`off ${text}`)
          }
          const own = (parent.textContent ?? '').replace(/\s+/g, ' ').trim()
          if (own.length <= 12 && parent.scrollWidth > parent.clientWidth + 1) {
            problems.push(`clip ${text}`)
          }
        }
        node = walker.nextNode()
      }
    }
    const phrases = [
      'External system',
      'Payments and banking',
      'Waiting for materials',
      'Not agreed',
      '完成的任务 0',
      'Done tasks 0',
      '外部系统',
      '未指定',
      '未约定',
    ]
    const body = document.body.innerText
    for (const phrase of phrases) {
      if (!body.includes(phrase)) continue
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
      let found = false
      let node = walker.nextNode()
      while (node) {
        const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim()
        if (text === phrase) {
          const rects = lineRects(node)
          if (rects.length > 0) {
            found = true
            if (rects.length > 1) problems.push(`phrase ${phrase}`)
            const rect = rects[0]
            if (rect && (rect.right > window.innerWidth + 1 || rect.left < -1)) {
              problems.push(`phrase-off ${phrase}`)
            }
          }
        }
        node = walker.nextNode()
      }
      if (!found) problems.push(`missing-node ${phrase}`)
    }
    if (body.includes('— – —')) problems.push('empty range')
    return problems.slice(0, 12).join('\n')
  })
  expect(report, path).toBe('')
}

test('list tables fit 1280 and 1440 in both languages', async ({ page }, info) => {
  test.setTimeout(180_000)
  const code = projectCode('l', runId(info.config.metadata))
  const requirementName = longText('会员结账', 120)
  const poolName = longText('需求池', 120)
  const taskName = longText('结账任务', 120)
  const bugTitle = longText('金额少一分', 180)
  const caseTitle = longText('用例标题', 180)
  const runName = longText('测试单', 180)
  const depName = longText('收款接口', 180)
  const party = longText('对岸清算行', 180)
  const needed = longText('测试商户号和报文', 240)
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '宽表市集')

  await post(page, `/api/projects/${code}/versions`, { code: 'v1.0', scope: '第一版收银，虚构' })
  await post(page, `/api/projects/${code}/requirements`, {
    name: requirementName,
    version: 'v1.0',
  })
  await post(page, `/api/projects/${code}/requirements`, { name: poolName })
  await post(page, `/api/projects/${code}/requirements/REQ-001/tasks`, {
    phase: 'requirement',
    name: taskName,
    doneWhen: '金额和标价一致',
  })
  await post(page, `/api/projects/${code}/bugs`, {
    title: bugTitle,
    steps: '商品标价和结账金额对不上，这是虚构的重现步骤。',
    severity: 2,
    priority: 1,
    kind: 'code',
    requirement: 'REQ-001',
  })
  await post(page, `/api/projects/${code}/cases`, {
    title: caseTitle,
    requirement: 'REQ-001',
    kind: 'performance',
    steps: [{ action: '结账', expected: '金额一致' }],
  })
  await post(page, `/api/projects/${code}/test-runs`, { name: runName, version: 'v1.0' })
  await post(page, `/api/projects/${code}/dependencies`, {
    name: depName,
    party,
    kind: 'system',
    needed,
    requirements: ['REQ-001'],
  })
  await post(page, `/api/projects/${code}/dependencies`, {
    name: '结算通道',
    party: '对岸清算',
    kind: 'payment',
    needed: '报文样例',
    requirements: ['REQ-001'],
  })
  await post(page, `/api/projects/${code}/blockers`, {
    summary: '等对岸清算报文',
    waitingOn: '对岸',
    requirements: ['REQ-001'],
  })
  await post(page, `/api/projects/${code}/sprints`, {
    version: 'v1.0',
    name: longText('迭代', 80),
    goal: longText('目标', 80),
  })
  const environment = (await (
    await post(page, `/api/projects/${code}/environments`, {
      name: '联调环境虚构',
      purpose: 'test',
      url: 'https://example.com/stage',
    })
  ).json()) as { id: string }
  await post(page, `/api/projects/${code}/deployments`, {
    environmentId: environment.id,
    version: 'v1.0',
    commit: 'cafebabe',
    result: 'rolled_back',
    requirements: ['REQ-001'],
  })

  const paths = [
    '/projects?layout=table',
    '/projects?view=overview',
    `/projects/${code}/backlog`,
    `/projects/${code}/requirements`,
    `/projects/${code}/versions`,
    `/projects/${code}/sprints`,
    `/projects/${code}/tasks`,
    `/projects/${code}/bugs`,
    `/projects/${code}/cases`,
    `/projects/${code}/cases?view=coverage`,
    `/projects/${code}/test-runs`,
    `/projects/${code}/reviews`,
    `/projects/${code}/delivery`,
    `/projects/${code}/docs`,
    `/projects/${code}/dependencies`,
    `/projects/${code}/environments`,
    `/projects/${code}/blockers`,
  ]
  for (const width of [1280, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    for (const locale of ['zh-CN', 'en'] as const) {
      await useLocale(page, locale)
      for (const path of paths) await fit(page, path)
    }
  }
})
