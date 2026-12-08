import { mkdir } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'
import { adminEmail, adminName, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool } from './mcp'
import { createProject, createVersion, dialog, login, projectCode, runId, side } from './support'

const shotDir = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '../../docs/4_开发/截图/2026-12-07-进度计划',
)

// The shared fixture writes zh-CN before every document. A script added later
// runs later, so this language wins on the next page.goto.
async function pinLocale(page: Page, locale: 'en' | 'zh-CN') {
  await page.addInitScript((value) => {
    localStorage.setItem('guanka.locale', value)
  }, locale)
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

function planRow(page: Page, wbs: string) {
  const escaped = wbs.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return page.getByRole('row', { name: new RegExp(`^${escaped}\\s`) })
}

function milestoneCard(page: Page, name: string) {
  return page.locator('button.plan-card').filter({ hasText: name })
}

async function shoot(page: Page) {
  if (process.env.E2E_SCREENSHOTS !== '1') return
  await expect(page.locator('.toast')).toHaveCount(0)
  await page.waitForLoadState('networkidle')
  await page.waitForFunction(() => {
    const frames = document.querySelectorAll('.page-frame')
    const frame = frames[0]
    return frames.length === 1 && !!frame && getComputedStyle(frame).opacity === '1'
  })
  await page.evaluate(() => {
    window.scrollTo(0, 0)
    document.querySelector('.app-side')?.scrollTo(0, 0)
  })
  await mkdir(shotDir, { recursive: true })
  await page.screenshot({
    path: resolve(shotDir, '01-进度计划.jpg'),
    type: 'jpeg',
    quality: 80,
    animations: 'disabled',
  })
}

test('a progress plan from MCP through the page, in Chinese and English', async ({
  page,
}, info) => {
  const code = projectCode('p', runId(info.config.metadata))
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '北窗花店')
  await createVersion(page)

  await side(page).getByRole('link', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: 'AI 代理', exact: true }).click()
  await page.getByLabel('名称').fill('花店助手')
  await page.getByRole('button', { name: '添加代理' }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  expect(token).not.toBe('')
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()

  const task = (
    name: string,
    line: string,
    wbs: string,
    startsOn: string,
    dueOn: string,
    predecessors?: string[],
  ) => ({
    version: 'v1',
    phase: 'development',
    name,
    line,
    wbs,
    startsOn,
    dueOn,
    ...(predecessors ? { predecessors } : {}),
  })
  await callAgentTool(token, 'create_task', {
    tasks: [
      task('结账', '收银', '1.1', '2026-12-08', '2026-12-12'),
      task('找零', '收银', '1.2', '2026-12-12', '2026-12-16', ['1.1 FS']),
      task('小票', '收银', '1.3', '2026-12-12', '2026-12-18', ['1.2 SS']),
      task('包花', '包装', '2.1', '2026-12-09', '2026-12-15'),
      task('写卡片', '包装', '2.2', '2026-12-15', '2026-12-17', ['2.1 FS']),
      task('出发', '配送', '3.1', '2026-12-16', '2026-12-18', ['2.1 FS']),
      task('签收', '配送', '3.2', '2026-12-16', '2026-12-20', ['3.1 SS']),
    ],
  })
  await callAgentTool(token, 'create_milestone', {
    version: 'v1',
    name: '花材到齐',
    date: '2026-12-18',
    tasks: ['1.1'],
  })
  await callAgentTool(token, 'create_milestone', {
    version: 'v1',
    name: '周末开业',
    date: '2026-12-28',
    tasks: ['3.2'],
  })

  await side(page).getByRole('link', { name: '进度计划', exact: true }).click()
  await expect(page.getByRole('heading', { name: '进度计划', exact: true })).toBeVisible()
  await page.setViewportSize({ width: 1280, height: 900 })
  await shoot(page)
  const monthLabel = `${new Date().getFullYear()}年${new Date().getMonth() + 1}月`
  const monthGap = () =>
    page.evaluate((label) => {
      const pinned = Array.from(document.querySelectorAll('[role="columnheader"].plan-sticky'))
      const right = Math.max(...pinned.map((el) => el.getBoundingClientRect().right))
      const name = Array.from(document.querySelectorAll('.plan-month-name')).find((el) =>
        el.textContent?.includes(label),
      )
      if (!name || pinned.length === 0) return Number.NEGATIVE_INFINITY
      return name.getBoundingClientRect().left - right
    }, monthLabel)
  await expect.poll(monthGap).toBeGreaterThanOrEqual(-1)
  const gantt = page.getByTestId('plan-gantt')
  await gantt.evaluate((el) => {
    el.scrollLeft = 120
  })
  await expect.poll(monthGap).toBeGreaterThanOrEqual(-1)
  await page.getByRole('button', { name: '显示日期和前置', exact: true }).click()
  await expect(planRow(page, '1.1')).toContainText('结账')
  await expect(planRow(page, '1.2')).toContainText('1.1 FS')
  await expect(planRow(page, '1.3')).toContainText('1.2 SS')
  await expect(page.getByText('收银').first()).toBeVisible()
  await expect(page.getByText('包装').first()).toBeVisible()
  await expect(page.getByText('配送').first()).toBeVisible()
  await expect(milestoneCard(page, '花材到齐')).toBeVisible()
  await expect(page.getByRole('button', { name: 'M1 花材到齐 12-18', exact: true })).toBeVisible()
  await expect(milestoneCard(page, '周末开业')).toBeVisible()
  await expect(page.getByRole('button', { name: 'M2 周末开业 12-28', exact: true })).toBeVisible()

  await page.setViewportSize({ width: 1280, height: 600 })
  await gantt.scrollIntoViewIfNeeded()
  await expect
    .poll(async () => gantt.evaluate((el) => el.scrollHeight - el.clientHeight))
    .toBeGreaterThan(20)
  await gantt.evaluate((el) => {
    el.scrollTop = el.scrollHeight
  })
  const guideBottom = await page
    .locator('.plan-guide')
    .first()
    .evaluate((el) => el.getBoundingClientRect().bottom)
  const rowBottom = await page
    .getByRole('row')
    .last()
    .evaluate((el) => el.getBoundingClientRect().bottom)
  expect(guideBottom).toBeGreaterThanOrEqual(rowBottom - 2)
  await page.setViewportSize({ width: 1440, height: 900 })

  const checkout = page.getByRole('row').filter({ hasText: '结账' })
  await checkout.getByRole('button', { name: '编辑 1.1 结账', exact: true }).click()
  const edit = dialog(page, '改计划：1.1 结账')
  await edit.getByLabel('截止').fill('2026-12-19')
  await edit.getByRole('button', { name: '保存计划', exact: true }).click()
  await expect(page.getByText('已保存计划')).toBeVisible()
  await edit.getByRole('button', { name: '取消', exact: true }).click()
  await expect(edit).toBeHidden()
  await expect(page.getByRole('row').filter({ hasText: '结账' })).toContainText('2026-12-19')

  await milestoneCard(page, '花材到齐').click()
  const milestone = dialog(page, 'M1 花材到齐')
  await milestone.getByLabel('说明').fill('花材改由邻店调入')
  await milestone.getByRole('button', { name: '标为已达成', exact: true }).click()
  await expect(page.getByText('已标为达成')).toBeVisible()
  await milestone.getByRole('button', { name: '取消', exact: true }).click()
  await expect(milestoneCard(page, '花材到齐')).toContainText('已达成')

  await side(page).getByRole('link', { name: '看板', exact: true }).click()
  const block = page.getByTestId('board-milestones')
  await expect(block).toContainText('周末开业')
  await expect(block.getByRole('link', { name: '查看进度计划', exact: true })).toBeVisible()

  await pinLocale(page, 'en')
  await useLocale(page, 'en')
  await page.goto(`/projects/${code}/plan?version=v1`)
  await expect(page.getByRole('heading', { name: 'Progress plan', exact: true })).toBeVisible()
  await expect(planRow(page, '1.1')).toContainText('结账')
  await expect(page.getByText('收银').first()).toBeVisible()
  await expect(milestoneCard(page, '花材到齐')).toContainText('Reached')
  const change = page.getByRole('row').filter({ hasText: '找零' })
  await change.getByRole('button', { name: 'Edit 1.2 找零', exact: true }).click()
  const englishEdit = dialog(page, 'Edit plan: 1.2 找零')
  await englishEdit.getByLabel('Due').fill('2026-12-18')
  await englishEdit.getByRole('button', { name: 'Save plan', exact: true }).click()
  await expect(page.getByText('Plan saved')).toBeVisible()
  await englishEdit.getByRole('button', { name: 'Cancel', exact: true }).click()
  await page.getByRole('button', { name: 'Show dates and predecessors', exact: true }).click()
  await expect(page.getByRole('row').filter({ hasText: '找零' })).toContainText('2026-12-18')

  await page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('link', { name: 'Board', exact: true })
    .click()
  const englishBlock = page.getByTestId('board-milestones')
  await expect(englishBlock).toContainText('周末开业')
  await expect(
    englishBlock.getByRole('link', { name: 'View progress plan', exact: true }),
  ).toBeVisible()
})
