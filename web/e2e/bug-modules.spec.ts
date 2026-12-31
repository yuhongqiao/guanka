import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, detail, dialog, login, projectCode, runId } from './support'

test('sets up modules on the PC ledger, filters and files bugs without losing context', async ({
  page,
}, info) => {
  const code = projectCode('b', runId(info.config.metadata) + 'mod')
  const path = '/projects/' + code + '/bugs'
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '松河商店')
  const old = await page.request.post('/api' + path, { data: { title: '旧订单报错' } })
  expect(old.ok()).toBeTruthy()
  await page.goto(path)
  const settings = page.getByRole('button', { name: '模块设置', exact: true })
  const panel = dialog(page, '模块设置')
  const input = panel.getByRole('textbox')
  const filter = page.getByRole('combobox', { name: '功能模块', exact: true })
  const list = page.getByTestId('bug-list')
  await expect(filter).toBeHidden()
  await settings.click()
  const names = ['门店收银', '管理后台', '会员小程序', '库存管理', '订单结算', '停用端']
  for (const name of names) {
    await input.fill(name)
    await input.press('Enter')
    await expect(panel.getByText(name, { exact: true })).toBeVisible()
  }
  await input.fill('管理后台')
  await input.press('Enter')
  await expect(panel.getByRole('alert')).toContainText('同名模块')
  await panel.getByTitle('删除“停用端”').click()
  await panel.getByRole('button', { name: '确认删除' }).click()
  await expect(panel.getByText('停用端', { exact: true })).toHaveCount(0)
  await panel.screenshot({ path: info.outputPath('settings.png'), animations: 'disabled' })
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  await filter.selectOption('none')
  await expect(list).toContainText('旧订单报错')
  await list.getByTestId('quick-edit').click()
  const editor = list.getByTestId('bug-quick-edit')
  await editor.getByTestId('bug-module').selectOption({ label: '门店收银' })
  await editor.getByRole('button', { name: '保存' }).click()
  await expect(list).toBeHidden()
  await page.getByRole('tab', { name: '未关闭' }).click()
  await filter.selectOption({ label: '门店收银' })
  await expect(list).toContainText('旧订单报错')
  await page.reload()
  await expect(filter.locator('option:checked')).toHaveText('门店收银')
  await expect(page.getByRole('tab', { name: '未关闭' })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: '提缺陷', exact: true }).first().click()
  const sheet = dialog(page, '提缺陷')
  await expect(sheet.getByTestId('bug-module').locator('option:checked')).toHaveText('门店收银')
  await sheet.getByTestId('bug-title').fill('优惠券核销后金额未更新，刷新后仍显示核销前的应付金额')
  const shot = await sheet.locator('#bug-severity').screenshot({ animations: 'disabled' })
  await sheet
    .getByTestId('attachment-field')
    .locator('input[type=file]')
    .setInputFiles(
      [1, 2, 3].map((n) => ({ name: '核销' + n + '.png', mimeType: 'image/png', buffer: shot })),
    )
  await sheet.getByTestId('bug-save').click()
  await expect(sheet.getByTestId('attachment-image')).toHaveCount(3)
  await sheet.getByRole('link', { name: /打开详情/ }).click()
  await expect(detail(page, '功能模块')).toHaveText('门店收银')
  await page.getByRole('button', { name: '编辑缺陷', exact: true }).click()
  const edit = dialog(page, '编辑缺陷')
  await edit.getByTestId('bug-module').selectOption({ label: '会员小程序' })
  await edit.getByRole('button', { name: '保存', exact: true }).click()
  await expect(detail(page, '功能模块')).toHaveText('会员小程序')
  const modules = await (await page.request.get('/api/projects/' + code + '/bug-modules')).json()
  for (const [index, title] of [
    '商品价格修改后列表没有刷新',
    '库存预警邮件重复发送',
    '退款后积分未退回',
    '导出订单缺少门店名称',
    '组合支付成功后订单列表仍显示待付款，刷新页面后优惠金额和实际收款金额与收银小票不一致',
  ].entries()) {
    const res = await page.request.post('/api' + path, {
      data: {
        title,
        moduleId: modules.items[index].id,
        steps: '保存后返回列表，刷新后仍可复现。',
        dueOn: '2027-01-16',
        severity: (index % 4) + 1,
        priority: 4 - (index % 4),
      },
    })
    expect(res.ok()).toBeTruthy()
  }
  await page.goto(path)
  await settings.click()
  await panel.getByTitle('重命名“门店收银”').click()
  await input.fill('收银终端')
  await panel.getByRole('button', { name: '保存' }).click()
  await expect(panel.getByText('收银终端', { exact: true })).toBeVisible()
  await panel.getByTitle('删除“收银终端”').click()
  await panel.getByRole('button', { name: '确认删除' }).click()
  await expect(panel.getByRole('alert')).toContainText('不能删除')
  await page.keyboard.press('Escape')
  await expect(list).toContainText('收银终端')
  await expect(list.locator('.primary + td').getByTestId('bug-thumbnail')).toHaveCount(3)
  for (const width of [1920, 1440, 1280]) {
    await page.setViewportSize({ width, height: 900 })
    const search = await page.getByTestId('bug-search').boundingBox()
    expect((await filter.boundingBox())!.y).toBeCloseTo(search!.y, 0)
    const ledger = await list.boundingBox()
    expect(ledger!.x).toBeCloseTo(search!.x, 0)
    expect(ledger!.width).toBeCloseTo((await page.locator('.filter-bar').boundingBox())!.width, 0)
    const titleCell = list.locator('td.primary').filter({ hasText: '组合支付成功' })
    const bounds = await titleCell.getByRole('link', { name: /^组合支付成功/ }).boundingBox()
    const cell = await titleCell.boundingBox()
    expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(cell!.y + cell!.height)
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(cell!.x + cell!.width)
    const creator = list.locator('.bug-creator').first()
    const date = list.locator('.ledger-row time').first()
    const stacked = (await date.boundingBox())!.y >= (await creator.boundingBox())!.y + 12
    expect(stacked).toBe(width !== 1920)
    await page.screenshot({
      path: info.outputPath('modules-' + width + '.png'),
      animations: 'disabled',
    })
    expect(await list.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(2)
  }
  await list.getByRole('button', { name: '收银终端' }).first().click()
  await expect(list.locator('.ledger-row')).toHaveCount(2)
  await expect(filter.locator('option:checked')).toHaveText('收银终端')
  await list.getByRole('button', { name: '收银终端' }).first().click()
  await expect(filter).toHaveValue('')
  await expect(list.locator('.ledger-row')).toHaveCount(7)
  await filter.selectOption({ label: '收银终端' })
  await expect(list.locator('.ledger-row')).toHaveCount(2)
  await filter.selectOption({ label: '全部模块' })
  await expect(list.locator('.ledger-row')).toHaveCount(7)
})
