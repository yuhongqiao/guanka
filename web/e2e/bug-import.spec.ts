import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool } from './mcp'
import { createProject, detail, dialog, login, projectCode, runId } from './support'

test('preview a historical bug, retain original people and dates, filter by its new module', async ({
  page,
}, info) => {
  const code = projectCode('b', runId(info.config.metadata) + 'imp')
  const path = '/projects/' + code
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '历史缺陷核对')
  await page.goto(path + '/settings?tab=agents')
  await page.locator('#agent-name').fill('迁移助手')
  await page.getByRole('button', { name: '添加代理', exact: true }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()

  const input = {
    source: 'zentao',
    reason: '旧系统复核记录已确认',
    items: [
      {
        externalId: '135',
        title: '退款后订单金额未刷新',
        steps: '完成退款后返回订单列表。',
        moduleName: '门店收银',
        status: 'closed',
        resolution: 'fixed',
        reporter: { name: '原测试' },
        assignee: { name: '原负责人' },
        resolver: { name: '原开发' },
        closer: { name: '原复核人' },
        createdAt: '2024-04-12T10:00:00Z',
        resolvedAt: '2024-04-13T10:00:00Z',
        closedAt: '2024-04-14T10:00:00Z',
      },
    ],
  }
  await expect(callAgentTool(token, 'import_bugs', input)).rejects.toThrow('FORBIDDEN')
  await page.getByRole('button', { name: '代理权限 · 0/26' }).click()
  const grant = dialog(page, '迁移助手 · 代理权限')
  await grant.getByRole('checkbox', { name: /^导入历史缺陷/ }).check()
  await grant.getByRole('checkbox', { name: /^关闭缺陷/ }).check()
  await grant.getByRole('button', { name: '确认保存权限' }).click()
  await expect(page.getByRole('button', { name: '代理权限 · 2/26' })).toBeVisible()
  const preview = (await callAgentTool(token, 'import_bugs', input)).structuredContent!
  expect(preview.committed).toBe(false)
  expect(preview.items).toMatchObject([
    { action: 'create', moduleName: '门店收银', createModule: true },
  ])
  // Keep the first preview open while a second batch is reviewed.
  const second = (
    await callAgentTool(token, 'import_bugs', {
      source: input.source,
      reason: input.reason,
      items: [
        {
          externalId: '136',
          title: '库存未刷新',
          status: 'active',
          reporter: { name: '原测试' },
          assignee: {},
          createdAt: '2024-04-10T10:00:00Z',
        },
      ],
    })
  ).structuredContent!
  const done = await callAgentTool(token, 'import_bugs', {
    previewId: preview.previewId,
    confirm: true,
  })
  expect(done.structuredContent?.committed).toBe(true)
  const next = await callAgentTool(token, 'import_bugs', {
    previewId: second.previewId,
    confirm: true,
  })
  expect(next.structuredContent).toMatchObject({
    committed: true,
    items: [{ externalId: '136', status: 'active' }],
  })

  // The second import has a higher number but an earlier creation date.
  const newest = await callAgentTool(token, 'list_bugs', { limit: 1 })
  expect(newest.structuredContent).toMatchObject({ items: [{ title: '退款后订单金额未刷新' }] })
  await page.goto(path + '/bugs')
  const list = page.getByTestId('bug-list')
  const first = list.locator('.ledger-row').first()
  const status = list.getByRole('button', { name: '状态', exact: true })
  await expect(first).toContainText('退款后订单金额未刷新')
  await status.click()
  await expect(first).toContainText('库存未刷新')
  await page.reload()
  await expect(first).toContainText('库存未刷新')
  await status.click()
  await expect(first).toContainText('退款后订单金额未刷新')
  await list.getByRole('button', { name: '创建日期' }).click()
  await expect(list.locator('th[aria-sort="descending"] button')).toHaveText('创建日期')
  await page.getByRole('tab', { name: '已关闭' }).click()
  const filter = page.getByRole('combobox', { name: '功能模块', exact: true })
  await filter.selectOption({ label: '门店收银' })
  await expect(filter.locator('option:checked')).toHaveText('门店收银')
  await expect(list).toContainText('原负责人')
  await expect(list.locator('.bug-creator')).toContainText(/历史\s*原测试/)
  await expect(list.locator('.ledger-row time')).toHaveText('2024-04-12')
  await list.getByTestId('expand-bug').click()
  await expect(list).toContainText('zentao #135')
  await expect(list).toContainText('原复核人')
  const owner = list.locator('.bug-owner')
  for (const width of [1280, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    expect(await owner.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
    expect(await list.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(2)
    await page.screenshot({
      path: info.outputPath('ledger-' + width + '.png'),
      animations: 'disabled',
    })
  }
  await list.getByRole('link', { name: '退款后订单金额未刷新' }).click()
  await expect(detail(page, '状态')).toContainText('已关闭')
  await expect(detail(page, '指派给')).toContainText(/历史\s*原负责人/)
  await expect(detail(page, '报告人')).toContainText('原测试')
  await expect(detail(page, '历史来源')).toContainText(/zentao #135.*创建于 2024-04-12/s)
  await expect(detail(page, '解决人')).toContainText(/原开发.*2024-04-13/s)
  await expect(detail(page, '关闭人')).toContainText(/原复核人.*2024-04-14/s)
  await expect(page.getByText(/导入了历史缺陷.*旧系统复核记录已确认/)).toBeVisible()
  await page.screenshot({
    path: info.outputPath('detail.png'),
    fullPage: true,
    animations: 'disabled',
  })
})
