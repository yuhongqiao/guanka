import { adminEmail, adminName, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId, side } from './support'

test('reviews bugs and updates them without leaving the filtered PC ledger', async ({
  page,
}, info) => {
  const code = projectCode('l', runId(info.config.metadata) + 'ledger')
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '北岸书店')
  const seed = [
    ['搜索框清空后列表没有恢复', '清除关键字后，列表仍然只显示上一次搜索的结果。'],
    ['发票抬头填写后丢失', '返回购物车，重新进入确认订单页，抬头需要重新填写。'],
    ['部分商品详情的封面显示不全', '横版图片只显示一半。'],
    ['店员修改数量后库存未同步', '保存后返回列表仍显示旧数值，刷新后恢复正常。'],
    ['订单导出缺少门店名称', '导出所选时间段的订单，在表格中只看到门店编号，无法区分同名分店。'],
    [
      '切换门店后购物车金额未更新，进入结算页再返回购物车仍显示上一个门店的优惠金额',
      '**复现环境**\n\n测试门店\n\n**重现步骤**\n\n加入购物车后切换到新店。\n\n**预期结果**\n\n显示新店价格。\n\n**实际结果**\n\n购物车仍然显示上一家门店的折扣金额，点击结算后实付金额发生变化。',
    ],
  ]
  for (const [index, [title, steps]] of seed.entries()) {
    const res = await page.request.post(`/api/projects/${code}/bugs`, {
      data: {
        title,
        steps,
        kind: 'code',
        severity: (index % 4) + 1,
        priority: 4 - (index % 4),
        dueOn: '2027-01-16',
      },
    })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await side(page).getByRole('link', { name: '缺陷', exact: true }).click()
  const list = page.getByTestId('bug-list')
  const row = list.locator('.ledger-row').first()
  const title = row.locator('.primary a')
  const titleWraps = () =>
    title.evaluate((link) => {
      const range = document.createRange()
      range.selectNodeContents(link)
      const cell = link.closest('td')!.getBoundingClientRect()
      const lines = Array.from(range.getClientRects())
      return (
        lines.length > 1 &&
        lines.every((line) => line.right <= cell.right && line.bottom <= cell.bottom)
      )
    })
  await expect(row).toContainText('折扣金额')
  expect(await titleWraps()).toBe(true)
  await expect(row).not.toContainText('新店价格')
  await page.getByRole('button', { name: '展开全部描述' }).click()
  await expect(row).toContainText('新店价格')
  await expect(list.getByTestId('comment-body')).toHaveCount(0)
  await page.getByRole('button', { name: '收起全部描述' }).click()
  const fits = async () =>
    expect(await list.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(2)
  await fits()
  await row.getByTestId('quick-edit').click()
  const editor = page.getByTestId('bug-quick-edit')
  await editor.getByTestId('edit-severity').selectOption('1')
  await editor.getByTestId('edit-priority').selectOption('1')
  await editor.getByTestId('edit-due').fill('2027-01-10')
  await editor.getByRole('button', { name: '保存' }).click()
  await expect(row).toContainText('2027-01-10')
  await expect(row).toContainText('致命')
  await row.getByRole('button', { name: '写备注' }).click()
  await expect(list.getByTestId('comment-body')).toBeFocused()
  await list.getByTestId('comment-body').fill('已在测试门店复现，见截图。')
  await list.getByRole('button', { name: '发送' }).click()
  await expect(row).toContainText('测试门店复现')
  const second = list.locator('.ledger-row').nth(1)
  await second.getByTestId('expand-bug').click()
  await list
    .getByTestId('comment-body')
    .first()
    .evaluate(
      (node, data) => {
        const clipboardData = new DataTransfer()
        const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
        clipboardData.items.add(new File([bytes], '门店.png', { type: 'image/png' }))
        node.dispatchEvent(
          new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }),
        )
      },
      (await row.screenshot()).toString('base64'),
    )
  await expect(row.getByTestId('bug-files')).toHaveText('1')
  await expect(list.getByTestId('attachment-image')).toHaveCount(1)
  await expect(second.getByTestId('bug-files')).toHaveCount(0)
  await second.getByTestId('expand-bug').click()
  await fits()
  await expect(page.locator('.toast')).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('expanded.png'), animations: 'disabled' })
  await row.getByTestId('expand-bug').click()
  await row.getByRole('button', { name: '指派' }).click()
  const assign = dialog(page, '指派')
  await assign.getByTestId('assign-person').selectOption({ label: adminName })
  await assign.locator('.overlay-foot').getByRole('button', { name: '指派' }).click()
  await expect(row).toContainText(adminName)
  await page.setViewportSize({ width: 1280, height: 820 })
  await fits()
  expect(await titleWraps()).toBe(true)
  await expect(row.locator('.primary + td').getByTestId('bug-thumbnail')).toHaveCount(1)
  await expect(page.locator('.toast')).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('ledger.png'), animations: 'disabled' })
  await page.getByTestId('bug-search').fill('折扣金额')
  await page.getByTestId('bug-search').press('Enter')
  await expect(list.locator('.ledger-row')).toHaveCount(1)
  await page.getByTestId('filter-priority').selectOption('1')
  await expect(page).toHaveURL(/priority=1/)
  await page.reload()
  await expect(page.getByTestId('bug-search')).toHaveValue('折扣金额')
  await expect(list.locator('.ledger-row')).toHaveCount(1)
  await row.getByRole('button', { name: '解决', exact: true }).click()
  await dialog(page, '解决').locator('.overlay-foot').getByRole('button', { name: '解决' }).click()
  await expect(row).toContainText('已修复')
  await fits()
  await row.getByTestId('verify-bug').click()
  await dialog(page, '关闭').locator('.overlay-foot').getByRole('button', { name: '关闭' }).click()
  await expect(row).toContainText('已关闭')
  await expect(page).toHaveURL(/bugs\?.*priority=1/)
  const closed = page.getByRole('tab', { name: '已关闭', exact: true })
  await closed.click()
  await page.getByTestId('filter-images').click()
  await expect(page).toHaveURL(/hasImage=1/)
  await page.reload()
  await expect(closed).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByTestId('filter-images')).toHaveAttribute('aria-pressed', 'true')
  await expect(row).toContainText('已关闭')
  const thumb = row.getByTestId('bug-thumbnail')
  await expect(thumb.locator('img')).toHaveAttribute('src', /thumbnail=true/)
  await expect
    .poll(() => thumb.locator('img').evaluate((img) => (img as HTMLImageElement).naturalWidth))
    .toBe(192)
  await fits()
  await thumb.click()
  const preview = page.locator('.image-preview img')
  await expect(preview).toBeVisible()
  await expect
    .poll(() => preview.evaluate((img) => (img as HTMLImageElement).naturalWidth))
    .toBeGreaterThan(192)
  await page.keyboard.press('Escape')
  await expect(preview).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('closed.png'), animations: 'disabled' })
  await row.getByTestId('expand-bug').click()
  await list.getByRole('button', { name: '删除', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: '删除', exact: true }).click()
  await expect(list).toBeHidden()
  await page.getByTestId('filter-images').click()
  await expect(row).toContainText('已关闭')
  await expect(thumb).toHaveCount(0)
})
