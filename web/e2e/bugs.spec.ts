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
  await sheet.getByLabel('标题').fill('结账时金额少了一分')
  await sheet.getByLabel('重现步骤').fill('商品标价 10.00，结账页显示 9.99。')
  await sheet.getByTestId('bug-save').click()
  await sheet.getByRole('link', { name: /打开详情/ }).click()

  await expect(detail(page, '状态')).toContainText('激活')
  await expect(detail(page, '报告人')).toContainText(adminName)

  await page.getByRole('button', { name: '指派', exact: true }).click()
  const assign = dialog(page, '指派')
  await assign.locator('#assign-person').selectOption({ label: adminName })
  await assign.locator('.overlay-foot').getByRole('button', { name: '指派' }).click()
  await expect(assign).toBeHidden()
  await expect(detail(page, '状态')).toContainText('激活')
  await expect(detail(page, '指派给')).toContainText(adminName)

  await page.getByRole('button', { name: '解决', exact: true }).click()
  const resolve = dialog(page, '解决')
  await expect(resolve.locator('#resolve-kind').locator('option:checked')).toHaveText('已修复')
  await resolve.locator('.overlay-foot').getByRole('button', { name: '解决' }).click()
  await expect(resolve).toBeHidden()
  await expect(detail(page, '状态')).toContainText('已解决')
  await expect(page.getByTestId('bug-resolver')).toContainText(adminName)

  await page.getByRole('button', { name: '关闭', exact: true }).click()
  const close = dialog(page, '关闭')
  await close.locator('.overlay-foot').getByRole('button', { name: '关闭' }).click()
  await expect(close).toBeHidden()
  await expect(detail(page, '状态')).toContainText('已关闭')
  await expect(detail(page, '关闭人')).toContainText(adminName)
})
