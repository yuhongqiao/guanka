import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import {
  createProject,
  createVersion,
  detail,
  dialog,
  login,
  projectCode,
  runId,
  side,
} from './support'

test('a failed test run files a bug that names the source case', async ({ page }, info) => {
  const code = projectCode('r', runId(info.config.metadata))
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '西岸茶铺')
  await createVersion(page)

  await side(page).getByRole('link', { name: '看板', exact: true }).click()
  await page.getByRole('button', { name: '登记需求', exact: true }).first().click()
  const requirement = dialog(page, '登记需求')
  await requirement.getByLabel('名称').fill('结账实收和标价一致')
  await requirement.getByLabel('验收标准').fill('标价 10.00 时实收也是 10.00')
  await requirement.locator('.overlay-foot').getByRole('button', { name: '登记需求' }).click()
  await expect(page).toHaveURL(/\/requirements\/REQ-001$/)

  await side(page).getByRole('link', { name: '用例', exact: true }).click()
  await page.getByRole('button', { name: '建用例', exact: true }).first().click()
  const caseSheet = dialog(page, '建用例')
  await caseSheet.getByLabel('标题').fill('结账金额和实收一致')
  await caseSheet.getByLabel('需求').selectOption('REQ-001')
  await caseSheet.getByLabel('操作 1').fill('把标价 10.00 的商品加入结账')
  await caseSheet.getByLabel('预期结果 1').fill('实收显示 10.00')
  await caseSheet.getByTestId('case-save').click()
  await expect(caseSheet).toBeHidden()
  const caseRow = page.getByRole('row', { name: /结账金额和实收一致/ })
  const caseCode = (await caseRow.getByRole('link').innerText()).trim()
  expect(caseCode).toMatch(/^C-\d+$/)

  await side(page).getByRole('link', { name: '测试单', exact: true }).click()
  await page.getByRole('button', { name: '建测试单', exact: true }).first().click()
  const runSheet = dialog(page, '建测试单')
  await runSheet.getByLabel('名称').fill('第一轮结账')
  await runSheet.getByLabel('版本').selectOption('v1')
  await runSheet.getByTestId('run-save').click()
  await expect(page).toHaveURL(/\/test-runs\//)

  await page.getByRole('button', { name: '加入用例', exact: true }).first().click()
  const add = dialog(page, '加入用例')
  await add.getByLabel('需求').selectOption('REQ-001')
  await add.locator('.overlay-foot').getByRole('button', { name: '加入用例' }).click()
  await expect(add).toBeHidden()

  await page.getByRole('group', { name: '结果' }).getByRole('radio', { name: '失败' }).check()
  await page.getByLabel('实际结果').fill('实收显示 9.99')
  const shot = await page.getByTestId('run-current').screenshot({ animations: 'disabled' })
  await page.getByTestId('file-bug').click()
  const bugDialog = dialog(page, '提缺陷')
  await bugDialog.getByRole('radio', { name: '3 一般' }).check()
  await bugDialog
    .locator('input[type=file]')
    .setInputFiles({ name: '结账.png', mimeType: 'image/png', buffer: shot })
  await expect(bugDialog.getByTestId('staged-image')).toBeVisible()
  await bugDialog.screenshot({ path: info.outputPath('case.png'), animations: 'disabled' })
  await bugDialog.getByTestId('confirm-bug').click()
  await expect(bugDialog).toBeHidden()
  await page.getByTestId('save-result').click()

  const last = page.getByTestId('last-result')
  await expect(last).toContainText('失败')
  await expect(last).toContainText('实收显示 9.99')
  await last.getByRole('link').click()
  await expect(detail(page, '来源用例')).toContainText(caseCode)
  await expect(page.getByRole('link', { name: '结账.png', exact: true })).toBeVisible()
})
