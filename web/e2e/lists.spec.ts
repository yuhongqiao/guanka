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

// The shared fixture writes zh-CN before every document. A script added later
// runs later, so this round's language wins on the next page.goto.
async function pinLocale(page: Page, locale: 'en' | 'zh-CN') {
  await page.addInitScript((value) => {
    localStorage.setItem('guanka.locale', value)
  }, locale)
}

async function fit(page: Page, path: string, locale: 'en' | 'zh-CN') {
  await page.goto(path)
  await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  // The inbox keeps a connection open. AsyncState is busy even before its skeleton appears.
  await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0)
  await expect(page.locator('main [role="alert"]')).toHaveCount(0)
  await expect(page.getByText('加载中…', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Loading…', { exact: true })).toHaveCount(0)
  const report = await page.evaluate((currentPath: string) => {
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
    function lineCount(el: Element) {
      const tops: number[] = []
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
      let node = walker.nextNode()
      while (node) {
        const parent = node.parentElement
        if (!parent || parent.closest('.sr-only') || !(node.textContent || '').trim()) {
          node = walker.nextNode()
          continue
        }
        const rects = lineRects(node)
        for (let i = 0; i < rects.length; i += 1) {
          const rect = rects[i]
          if (!rect || rect.height < 1 || rect.width < 0.5) continue
          if (!tops.some((top) => Math.abs(top - rect.top) < 3)) tops.push(rect.top)
        }
        node = walker.nextNode()
      }
      return tops.length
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
          // Overview headers may break at a space. A short value still may not.
          if (rects.length > 1 && !parent.closest('th.head-wrap')) problems.push(`wrap ${text}`)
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
      let exact = false
      let insideLonger = false
      let node = walker.nextNode()
      while (node) {
        const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim()
        if (text === phrase) {
          const rects = lineRects(node)
          if (rects.length > 0) {
            exact = true
            if (rects.length > 1) problems.push(`phrase ${phrase}`)
            const rect = rects[0]
            if (rect && (rect.right > window.innerWidth + 1 || rect.left < -1)) {
              problems.push(`phrase-off ${phrase}`)
            }
          }
        } else if (text.includes(phrase)) {
          // A boundary sentence quotes the status. That is not a short value.
          insideLonger = true
        }
        node = walker.nextNode()
      }
      if (!exact && !insideLonger) problems.push(`missing-node ${phrase}`)
    }
    if (body.includes('— – —')) problems.push('empty range')
    function contentWidth(cell: Element) {
      const pieces: { top: number; left: number; right: number }[] = []
      function addRect(rect: DOMRect | null) {
        if (!rect || rect.width < 0.5 || rect.height < 0.5) return
        pieces.push({ top: rect.top, left: rect.left, right: rect.right })
      }
      const widgets = cell.querySelectorAll(
        'button, input, select, svg, .status, .pill, .sev, .phase-cell, .rounded-full, .commit-ref',
      )
      const widgetList: Element[] = []
      for (let i = 0; i < widgets.length; i += 1) {
        const el = widgets.item(i)
        if (!el || el.closest('.sr-only')) continue
        widgetList.push(el)
        addRect(el.getBoundingClientRect())
      }
      const range = document.createRange()
      const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT)
      let node = walker.nextNode()
      while (node) {
        const parent = node.parentElement
        const hidden = !parent || parent.closest('.sr-only')
        const inWidget = parent ? widgetList.some((widget) => widget.contains(parent)) : false
        if (hidden || inWidget || !(node.textContent || '').trim()) {
          node = walker.nextNode()
          continue
        }
        range.selectNodeContents(node)
        const rects = range.getClientRects()
        for (let i = 0; i < rects.length; i += 1) addRect(rects.item(i))
        node = walker.nextNode()
      }
      const lines: { top: number; left: number; right: number }[] = []
      for (const piece of pieces) {
        const line = lines.find((candidate) => Math.abs(candidate.top - piece.top) < 3)
        if (!line) lines.push({ ...piece })
        else {
          line.left = Math.min(line.left, piece.left)
          line.right = Math.max(line.right, piece.right)
        }
      }
      let max = 0
      for (const line of lines) max = Math.max(max, line.right - line.left)
      return max
    }
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
    const tables = document.querySelectorAll('table.list-table')
    for (let t = 0; t < tables.length; t += 1) {
      const table = tables.item(t)
      if (!table) continue
      const heads = table.querySelectorAll('th[data-primary]')
      if (heads.length !== 1) {
        problems.push(`primary ${heads.length}`)
        continue
      }
      const head = heads.item(0)
      if (!head) continue
      const primaryIndex = (head as HTMLTableCellElement).cellIndex
      if (head.getBoundingClientRect().width < rem * 12 - 1) {
        problems.push(`primary-narrow ${Math.round(head.getBoundingClientRect().width)}`)
      }
      const rows = table.querySelectorAll('tr')
      let ellipsized = false
      for (let r = 0; r < rows.length; r += 1) {
        const cell = rows.item(r)?.cells.item(primaryIndex)
        if (!cell || cell.tagName === 'TH') continue
        const clips = cell.querySelectorAll('.cell-clip')
        for (let c = 0; c < clips.length; c += 1) {
          const clip = clips.item(c)
          if (!clip) continue
          if (
            clip.scrollWidth > clip.clientWidth + 1 ||
            clip.scrollHeight > clip.clientHeight + 1
          ) {
            ellipsized = true
          }
        }
      }
      if (ellipsized) {
        const colCount = head.parentElement?.children.length ?? 0
        for (let col = 0; col < colCount; col += 1) {
          if (col === primaryIndex) continue
          let colWidth = 0
          let limit = 0
          for (let r = 0; r < rows.length; r += 1) {
            const cell = rows.item(r)?.cells.item(col)
            if (!cell) continue
            colWidth = Math.max(colWidth, cell.getBoundingClientRect().width)
            const style = getComputedStyle(cell)
            const pad = parseFloat(style.paddingLeft) + parseFloat(style.paddingRight)
            limit = Math.max(limit, contentWidth(cell) + pad)
          }
          if (colWidth > limit + 8) {
            const sample = rows.item(0)?.cells.item(col)?.textContent?.replace(/\s+/g, ' ').trim()
            problems.push(
              `slack ${col} ${Math.round(colWidth)}>${Math.round(limit)} ${sample ?? ''}`,
            )
          }
        }
      }
      const tokens = table.querySelectorAll('.code-token')
      for (let i = 0; i < tokens.length; i += 1) {
        const token = tokens.item(i)
        if (!token) continue
        if (lineRects(token).length !== 1) {
          const text = (token.textContent ?? '').replace(/\s+/g, ' ').trim()
          problems.push(`code-line ${text}`)
        }
      }
      if (currentPath.endsWith('/environments')) {
        let dozen = false
        const cells = table.querySelectorAll('td.primary')
        for (let i = 0; i < cells.length; i += 1) {
          const cell = cells.item(i)
          if (!cell || cell.querySelectorAll('.code-token').length !== 12) continue
          dozen = true
          const lines = lineCount(cell)
          if (lines > 2) problems.push(`release-lines ${lines}`)
          if (cell.scrollHeight > cell.clientHeight + 1) problems.push('release-clip')
        }
        if (!dozen) problems.push('release-codes-missing')
      }
      if (currentPath.endsWith('/dependencies')) {
        const cells = table.querySelectorAll('td.codes')
        if (cells.length === 0) problems.push('dep-codes-missing')
        for (let i = 0; i < cells.length; i += 1) {
          const cell = cells.item(i)
          if (!cell) continue
          const lines = lineCount(cell)
          if (lines > 2) problems.push(`dep-lines ${lines}`)
          if (cell.scrollHeight > cell.clientHeight + 1) problems.push('dep-clip')
        }
      }
      if (table.classList.contains('delivery-table')) {
        const badges = table.querySelectorAll('td.phase .status')
        for (let i = 0; i < badges.length; i += 1) {
          const badge = badges.item(i)
          if (!badge) continue
          const range = document.createRange()
          range.selectNodeContents(badge)
          const rects = range.getClientRects()
          let top = -1
          for (let k = 0; k < rects.length; k += 1) {
            const rect = rects.item(k)
            if (!rect || rect.height < 1) continue
            if (top < 0) top = rect.top
            else if (Math.abs(rect.top - top) > 4) {
              problems.push('badge-wrap')
              break
            }
          }
        }
        const names = table.querySelectorAll('.req-name')
        for (let i = 0; i < names.length; i += 1) {
          const name = names.item(i)
          if (!name) continue
          if (
            name.scrollWidth > name.clientWidth + 1 ||
            name.scrollHeight > name.clientHeight + 1
          ) {
            problems.push('req-clip')
          }
        }
      }
    }
    return problems.slice(0, 12).join('\n')
  }, path)
  expect(report, path).toBe('')
}

test('list tables fit 1280 and 1440 in both languages', async ({ page }, info) => {
  test.setTimeout(180_000)
  const code = projectCode('l', runId(info.config.metadata))
  const requirementName = longText('会员结账', 120)
  const poolName = longText('待排期', 120)
  const taskName = longText('结账任务', 120)
  const bugTitle = longText('金额少一分', 180)
  const caseTitle = longText('用例标题', 180)
  const runName = longText('测试单', 180)
  const depName = longText('收款接口', 180)
  const party = longText('对岸清算行', 180)
  const needed = longText('测试商户号和报文', 240)
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, longText('宽表市集', 120))

  await post(page, `/api/projects/${code}/versions`, { code: 'v1.0', scope: '第一版收银，虚构' })
  await post(page, `/api/projects/${code}/requirements`, {
    name: requirementName,
    version: 'v1.0',
  })
  const versionCodes = ['REQ-001']
  for (let n = 2; n <= 12; n += 1) {
    const created = (await (
      await post(page, `/api/projects/${code}/requirements`, {
        name: `需求${n}`,
        version: 'v1.0',
      })
    ).json()) as { code: string }
    versionCodes.push(created.code)
  }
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
    requirements: versionCodes.slice(0, 8),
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
    requirements: versionCodes,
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
      await pinLocale(page, locale)
      await useLocale(page, locale)
      for (const path of paths) await fit(page, path, locale)
    }
  }
})
