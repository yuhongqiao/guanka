import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, createVersion, dialog, login, projectCode, runId } from './support'

test('reports and reviews screenshots from the filtered PC requirements list', async ({
  page,
}, info) => {
  const code = `${projectCode('r', runId(info.config.metadata))}f`
  await page.setViewportSize({ width: 1280, height: 820 })
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '枫叶票务')
  await createVersion(page)
  for (const name of [
    '订单支持按场次导出明细',
    '订单退款保留原始票价',
    '订单修改场次并同步座位信息',
  ]) {
    const response = await page.request.post(`/api/projects/${code}/requirements`, {
      data: { name, version: 'v1', priority: 'high', body: '**场次**' },
    })
    expect(response.ok(), await response.text()).toBeTruthy()
  }
  const path = `/projects/${code}/requirements?q=订单&version=v1&sort=code&order=asc`
  await page.goto(path)
  const requirements = page.url()
  const table = page.locator('table.list-table')
  const first = table.locator('tbody tr').first()
  await expect(first).toContainText('REQ-001')
  await expect(first.getByTestId('linked-bugs')).toHaveText(/0\s*\/\s*0/)
  await first.getByRole('link', { name: 'REQ-001', exact: true }).click()
  await page.locator('.work-detail nav').getByRole('link', { name: '需求', exact: true }).click()
  await expect(page).toHaveURL(requirements)
  await first.getByTestId('report-bug').click()
  const sheet = dialog(page, '提缺陷')
  const title = '导出后票价列为空'
  await expect(sheet.locator('#bug-requirement')).toHaveValue('REQ-001')
  await expect(sheet.locator('#bug-version')).toHaveValue('v1')
  await sheet.getByTestId('bug-title').fill(title)
  const close = sheet.locator('.overlay-foot').getByRole('button', { name: '关闭', exact: true })
  await close.click()
  await table.locator('tbody tr').nth(1).getByTestId('report-bug').click()
  await expect(sheet.getByTestId('bug-title')).toHaveValue('')
  await expect(sheet.locator('#bug-requirement')).toHaveValue('REQ-002')
  await close.click()
  await first.getByTestId('report-bug').click()
  await expect(sheet.getByTestId('bug-title')).toHaveValue(title)
  await expect(sheet.locator('#bug-requirement')).toHaveValue('REQ-001')
  await sheet.getByTestId('bug-save').click()
  await expect(sheet.getByRole('link', { name: /打开详情/ })).toBeVisible()
  await close.click()
  await expect(first.getByTestId('linked-bugs')).toHaveText(/1\s*\/\s*1/)
  await expect(page.locator('.toast')).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('requirements.png'), animations: 'disabled' })
  expect(
    await table.evaluate((el) => el.parentElement!.scrollWidth - el.parentElement!.clientWidth),
  ).toBeLessThanOrEqual(2)
  await first.getByTestId('linked-bugs').click()
  await expect(page).toHaveURL(/bugs\?requirement=REQ-001/)
  const list = page.getByTestId('bug-list')
  await expect(list).toContainText(title)
  const shot = await list.screenshot({ animations: 'disabled' })
  await page.getByRole('button', { name: '提缺陷', exact: true }).first().click()
  await expect(sheet.locator('#bug-requirement')).toHaveValue('REQ-001')
  await sheet.getByTestId('bug-title').fill('订单导出缺少时间')
  await sheet
    .getByTestId('attachment-field')
    .locator('input[type=file]')
    .setInputFiles(
      [1, 2, 3, 4].map((n) => ({ name: `票价${n}.png`, mimeType: 'image/png', buffer: shot })),
    )
  await sheet.getByTestId('bug-save').click()
  await expect(sheet.getByTestId('attachment-image')).toHaveCount(4)
  await close.click()
  const row = list.locator('.ledger-row').first()
  const thumbs = row.getByTestId('bug-thumbnail')
  await expect(thumbs).toHaveCount(3)
  await thumbs.nth(1).click()
  const viewer = page.locator('.image-preview')
  await expect(viewer).toContainText('2 / 4')
  await expect(viewer).toHaveClass(/from-thumb/)
  await viewer.getByRole('button', { name: '原始尺寸' }).click()
  await page.keyboard.press('ArrowRight')
  await expect(viewer).toContainText('3 / 4')
  await expect(viewer).toContainText('原始尺寸')
  await viewer.getByRole('button', { name: '下一张' }).click()
  await expect(viewer).toContainText('4 / 4')
  await expect(viewer.locator('img')).toHaveAttribute('alt', '票价1.png')
  await page.screenshot({ path: info.outputPath('gallery.png'), animations: 'disabled' })
  await page.keyboard.press('ArrowLeft')
  await expect(viewer).toContainText('3 / 4')
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  await page.setViewportSize({ width: 1440, height: 900 })
  await row.getByRole('button', { name: '写备注' }).click()
  const note = list.getByTestId('comment-body')
  const draft = '二次验证，仍可复现。'
  await note.fill(draft)
  await row.getByTestId('expand-bug').click()
  await expect(row).toContainText('继续写备注')
  const search = page.getByTestId('bug-search')
  await search.fill('票价')
  await search.press('Enter')
  await expect(list.locator('.ledger-row')).toHaveCount(1)
  await expect(row).not.toContainText('继续写备注')
  await search.fill('导出')
  await search.press('Enter')
  await expect(list.locator('.ledger-row')).toHaveCount(2)
  await row.getByRole('button', { name: '继续写备注' }).click()
  await expect(note).toHaveValue(draft)
  await note.press('Control+Enter')
  await expect(row).toContainText(draft)
  await expect(note).toHaveValue('')
  const bugs = page.url()
  await row.getByRole('link', { name: '订单导出缺少时间' }).click()
  await page.getByRole('link', { name: '返回列表' }).click()
  await expect(page).toHaveURL(bugs)
  await expect(search).toHaveValue('导出')
})
