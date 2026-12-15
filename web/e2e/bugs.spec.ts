import { adminEmail, adminName, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, detail, dialog, login, projectCode, runId, side } from './support'

test('bug moves from report through assign, resolve, and close', async ({ page }, info) => {
  const code = projectCode('b', runId(info.config.metadata))
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '南栈市集')

  await side(page).getByRole('link', { name: '缺陷', exact: true }).click()
  await page.getByRole('button', { name: '提缺陷', exact: true }).first().click()
  const sheet = dialog(page, '提缺陷')
  await expect(sheet).toBeVisible()
  await sheet.getByTestId('bug-title').fill('结账时金额少了一分')
  await sheet.getByLabel('重现步骤').fill('商品标价 10.00，结账页显示 9.99。')
  await sheet.getByTestId('bug-save').click()
  await sheet.getByRole('link', { name: /打开详情/ }).click()

  await expect(detail(page, '状态')).toContainText('激活')
  await expect(detail(page, '报告人')).toContainText(adminName)

  const detailActions = page.locator('.work-detail header')
  await detailActions.getByRole('button', { name: '指派', exact: true }).click()
  const assign = dialog(page, '指派')
  await assign.locator('#assign-person').selectOption({ label: adminName })
  await assign.locator('.overlay-foot').getByRole('button', { name: '指派' }).click()
  await expect(assign).toBeHidden()
  await expect(detail(page, '状态')).toContainText('激活')
  await expect(detail(page, '指派给')).toContainText(adminName)

  await detailActions.getByRole('button', { name: '解决', exact: true }).click()
  const resolve = dialog(page, '解决')
  await expect(resolve.locator('#resolve-kind').locator('option:checked')).toHaveText('已修复')
  await resolve.locator('.overlay-foot').getByRole('button', { name: '解决' }).click()
  await expect(resolve).toBeHidden()
  await expect(detail(page, '状态')).toContainText('已解决')
  await expect(page.getByTestId('bug-resolver')).toContainText(adminName)

  await detailActions.getByRole('button', { name: '关闭', exact: true }).click()
  const close = dialog(page, '关闭')
  await close.locator('.overlay-foot').getByRole('button', { name: '关闭' }).click()
  await expect(close).toBeHidden()
  await expect(detail(page, '状态')).toContainText('已关闭')
  await expect(detail(page, '关闭人')).toContainText(adminName)
})

test('the toolbar and table head stay put while a long list scrolls', async ({ page }, info) => {
  const code = `${projectCode('b', runId(info.config.metadata))}s`
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '滚动市集')
  for (let index = 0; index < 24; index += 1) {
    const response = await page.request.post(`/api/projects/${code}/bugs`, {
      data: {
        title: `结账少了一分 ${index + 1}`,
        steps: '商品标价和结账金额对不上。',
        severity: 2,
        priority: 1,
        kind: 'code',
      },
    })
    expect(response.ok(), await response.text()).toBeTruthy()
  }

  await side(page).getByRole('link', { name: '缺陷', exact: true }).click()
  const list = page.getByTestId('bug-list')
  await expect(list.locator('tbody tr')).toHaveCount(20)
  expect(
    await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight),
  ).toBe(true)
  expect(await page.evaluate(() => window.scrollY)).toBe(0)

  const menu = page.locator('.app-side')
  const menuBox = await menu.boundingBox()
  expect(menuBox).not.toBeNull()
  await menu.hover({ position: { x: 30, y: 120 } })
  await page.mouse.wheel(0, 600)
  await expect.poll(async () => menu.evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
  expect(await page.evaluate(() => window.scrollY)).toBe(0)

  await menu.evaluate((el) => {
    el.scrollTop = el.scrollHeight
  })
  expect(await menu.evaluate((el) => el.scrollHeight > el.clientHeight && el.scrollTop > 0)).toBe(
    true,
  )
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
  await expect(side(page).getByRole('link', { name: '系统信息', exact: true })).toBeInViewport()
  await page.mouse.wheel(0, 400)
  expect(await page.evaluate(() => window.scrollY)).toBe(0)

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const bar = await page.locator('.app-toolbar').boundingBox()
  const head = await list.locator('thead').boundingBox()
  expect(bar?.y).toBe(0)
  expect(head).not.toBeNull()
  expect(Math.abs((head?.y ?? 0) - (bar?.height ?? 0))).toBeLessThanOrEqual(2)
})
