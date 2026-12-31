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

test('a changed requirement and a fixed bug flag the source case until it passes', async ({
  page,
}, info) => {
  const code = projectCode('r', runId(info.config.metadata))
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '西岸茶铺')
  await createVersion(page)

  await side(page).getByRole('link', { name: '看板', exact: true }).click()
  await page.getByRole('button', { name: '登记需求', exact: true }).first().click()
  const requirement = dialog(page, '登记需求')
  await requirement.getByLabel('名称').fill('结账实收和标价一致')
  const prototype = 'https://example.com/checkout?screen=total&v=1#demo'
  await requirement.getByRole('button', { name: '原型链接' }).click()
  await requirement.getByLabel('原型链接').fill(prototype)
  await requirement.screenshot({ path: info.outputPath('prototype.png'), animations: 'disabled' })
  await requirement.getByLabel('验收标准').fill('标价 10.00 时实收也是 10.00')
  await requirement.locator('.overlay-foot').getByRole('button', { name: '登记需求' }).click()
  await expect(page).toHaveURL(/\/requirements\/REQ-001$/)

  const requirementURL = page.url()
  await expect(page.getByRole('link', { name: '原型', exact: true })).toHaveAttribute(
    'href',
    prototype,
  )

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
  const caseCode = (await caseRow.getByRole('link', { name: /^C-\d+$/ }).innerText()).trim()
  expect(caseCode).toMatch(/^C-\d+$/)

  const moduleButton = caseRow.getByRole('button', { name: '结账实收和标价一致' })
  await moduleButton.click()
  await expect(page.getByTestId('filter-requirement')).toHaveValue('REQ-001')
  await page.getByTestId('case-search').fill('标价')
  await page.getByTestId('case-search').press('Enter')
  await expect(page).toHaveURL(/q=/)
  await expect(moduleButton).toHaveAttribute('aria-pressed', 'true')
  await page.screenshot({ path: info.outputPath('module.png'), animations: 'disabled' })
  await page.goto(requirementURL)
  await page.getByRole('button', { name: '编辑需求', exact: true }).first().click()
  const edit = dialog(page, '编辑需求')
  await expect(edit.getByLabel('原型链接')).toHaveValue(prototype)
  await edit.getByLabel('验收标准').fill('实收保留两位小数，必须与标价相同')
  await edit.getByRole('button', { name: '保存', exact: true }).click()
  await expect(edit).toBeHidden()
  await page.getByRole('button', { name: /需求变更.*V2/ }).click()
  await expect(page.getByTestId('revision')).toContainText('实收保留两位小数')
  await page.getByRole('link', { name: '查看待重测用例' }).click()
  await expect(page.getByTestId('filter-retest')).toHaveValue('change')
  await expect(caseRow.getByRole('link', { name: /变更待重测.*REQ-001/ })).toBeVisible()

  await page.screenshot({ path: info.outputPath('retest.png'), animations: 'disabled' })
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
  const runURL = page.url()
  await expect(page.getByTestId('run-current')).toContainText('待修复')
  await last.getByRole('link').click()
  await expect(detail(page, '来源用例')).toContainText(caseCode)
  await expect(page.getByRole('link', { name: '结账.png', exact: true })).toBeVisible()
  await page
    .locator('.work-detail header')
    .getByRole('button', { name: '解决', exact: true })
    .click()
  const resolve = dialog(page, '解决')
  await resolve.locator('.overlay-foot').getByRole('button', { name: '解决' }).click()
  await expect(resolve).toBeHidden()

  await page.goto(runURL)
  await page.getByTestId('filter-result').selectOption('retest')
  const current = page.getByTestId('run-current')
  await expect(current.getByRole('link', { name: /待回归/ })).toBeVisible()
  await expect(current).toContainText('变更待重测')
  await expect(last).toContainText('失败')
  await page.screenshot({ path: info.outputPath('regression.png'), animations: 'disabled' })
  await current.getByRole('radio', { name: '通过' }).check()
  await page.getByTestId('save-result').click()
  await expect(current).toBeHidden()
  await page.getByTestId('filter-result').selectOption('')
  await expect(last).toContainText('通过')
  await expect(current).not.toContainText('待回归')
  await expect(current).not.toContainText('变更待重测')
})
