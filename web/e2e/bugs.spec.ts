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

test('the sticky ledger pager jumps across twelve pages and keeps the filtered address', async ({
  page,
}, info) => {
  const code = `${projectCode('b', runId(info.config.metadata))}s`
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '滚动市集')
  for (let index = 0; index < 221; index += 1) {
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

  const pager = page.getByTestId('list-pager')
  const rows = list.locator('tbody tr')
  const size = pager.getByRole('combobox', { name: '每页条数' })
  await expect(pager).toBeInViewport({ ratio: 1 })
  await expect(pager).toContainText('1–20')
  await expect(pager).toContainText('共 221 条')
  await page.getByTestId('filter-priority').selectOption('1')
  await expect(list.locator('th[aria-sort="descending"] button')).toHaveText('创建日期')
  await list.getByRole('button', { name: '编号', exact: true }).click()
  await expect(page).toHaveURL(/order=asc/)
  await expect(rows.first()).toContainText('结账少了一分 1')
  await rows.first().getByRole('checkbox').check()
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const bar = await page.locator('.app-toolbar').boundingBox()
  const head = await list.locator('thead').boundingBox()
  expect(bar?.y).toBe(0)
  expect(head).not.toBeNull()
  expect(Math.abs((head?.y ?? 0) - (bar?.height ?? 0))).toBeLessThanOrEqual(2)
  await expect(rows.last()).toBeInViewport({ ratio: 1 })
  await pager.getByRole('button', { name: '向后 5 页' }).click()
  await expect(pager).toContainText('101–120')
  await expect(pager.locator('[aria-current="page"]')).toHaveText('6')
  await expect(rows.first()).toContainText('结账少了一分 101')
  await expect(list.locator('input:checked')).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
  for (const width of [1440, 1280]) {
    await page.setViewportSize({ width, height: 820 })
    await expect(pager).toBeInViewport({ ratio: 1 })
    expect(await pager.evaluate((node) => node.getBoundingClientRect().height)).toBeLessThan(64)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      width,
    )
    await page.screenshot({
      path: info.outputPath('pager-' + width + '.png'),
      animations: 'disabled',
    })
  }
  await pager.getByRole('button', { name: '第 12 页' }).click()
  await expect(rows).toHaveCount(1)
  await expect(pager).toContainText('第 221 条')
  await expect(pager.getByRole('button', { name: '下一页' })).toBeDisabled()
  const jump = pager.getByRole('textbox')
  await jump.fill('9')
  await jump.press('Enter')
  await expect(pager).toContainText('161–180')
  await size.selectOption('50')
  await expect(pager).toContainText('151–200')
  await expect(rows).toHaveCount(50)
  await page.reload()
  await expect(size).toHaveValue('50')
  await expect(rows.first()).toContainText('结账少了一分 151')
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toMatchObject({
    priority: '1',
    sort: 'number',
    order: 'asc',
    offset: '150',
    size: '50',
  })
  await size.selectOption('100')
  await expect(rows).toHaveCount(100)
  await page.getByTestId('filter-severity').selectOption('2')
  await expect(pager).toContainText('1–100')
  await expect(rows.first()).toContainText('结账少了一分 1')
  expect(new URL(page.url()).searchParams.has('offset')).toBe(false)
  await size.selectOption('20')
  await expect(rows).toHaveCount(20)
  expect(new URL(page.url()).searchParams.has('size')).toBe(false)

  const stale = new URL(page.url())
  stale.searchParams.set('offset', '500')
  await page.goto(stale.href)
  await expect(page).toHaveURL(/offset=220/)
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText('结账少了一分 221')
})
