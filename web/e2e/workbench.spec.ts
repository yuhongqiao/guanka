import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId } from './support'

test('personal workbench handles original tickets without creating tasks', async ({
  page,
}, info) => {
  const project = projectCode('b', runId(info.config.metadata) + 'desk')
  await page.setViewportSize({ width: 1280, height: 820 })
  await login(page, adminEmail, adminPassword)
  await createProject(page, project, '青禾商店')
  const { id, name } = await (await page.request.get('/api/auth/me')).json()
  const post = async (target: string, data: Record<string, unknown>) => {
    const res = await page.request.post('/api/projects/' + project + '/' + target, { data })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await post('environments', { name: '集成环境', purpose: 'test' })
  await post('versions', { code: 'v1' })
  await post('versions/v1/tasks', {
    phase: 'development',
    name: '复核退款数据',
    doneWhen: '新旧账一致',
    assigneeUserId: id,
  })
  await post('requirements', {
    name: '退款单支持打印',
    version: 'v1',
    body: '支持热敏纸',
    team: { developerId: id, testerId: id, productId: id },
  })
  await post('bugs', { title: '合计金额小数位显示错误', steps: '连续录入两次折扣', userId: id })
  await page.goto('/my?project=' + project)
  const row = (code: string) => page.locator('[data-work-code="' + code + '"]')
  const handle = async (code: string) => {
    await row(code).getByRole('button', { name: '处理', exact: true }).click()
    await expect(row(code).getByTestId('work-panel')).toBeVisible()
  }
  const issue = row('BUG-1')
  await expect(issue).toContainText('待修复')
  await expect(page.locator('[data-work-code]')).toHaveCount(3)
  await expect(page.getByRole('button', { name: /^我的待办/ })).toHaveText(/我的待办\s*3$/)
  await expect(page.getByRole('button', { name: /^我的缺陷/ })).toHaveText(/我的缺陷\s*1$/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  )
  if (process.env.E2E_SCREENSHOTS === '1') await page.screenshot({ path: '../bin/desk-pc.png' })
  await handle('BUG-1')
  await expect(issue).toContainText('连续录入两次折扣')
  await issue.getByRole('button', { name: '解决', exact: true }).click()
  await dialog(page, '解决').getByRole('button', { name: '解决', exact: true }).click()
  await expect(issue).toContainText('待发布')
  await handle('BUG-1')
  await expect(issue.getByRole('button', { name: '关闭', exact: true })).toHaveCount(0)
  await issue.getByRole('button', { name: '登记发布', exact: true }).click()
  await dialog(page, '登记发布').getByRole('button', { name: '登记发布' }).click()
  await expect(issue).toContainText('待验证')
  await expect(issue).toContainText('环境：集成环境')
  await page.getByRole('button', { name: '我发起的' }).click()
  await expect(issue).toContainText('当前处理人：')
  await expect(issue).toContainText(name)
  await expect(issue).toContainText('待验证')
  await expect(row('T1')).toContainText('当前处理人：')
  if (process.env.E2E_SCREENSHOTS === '1')
    await page.screenshot({ path: '../bin/desk-tracking.png' })
  await page.getByRole('button', { name: /^我的待办/ }).click()
  await handle('BUG-1')
  await issue.getByRole('button', { name: '关闭', exact: true }).click()
  await dialog(page, '关闭').locator('button').filter({ hasText: '关闭' }).click()
  await expect(issue).toHaveCount(0)

  await handle('T1')
  await expect(row('T1')).toContainText('新旧账一致')
  await row('T1').locator('textarea').fill('已核对，无差异')
  await row('T1').getByRole('button', { name: '完成', exact: true }).click()
  await expect(row('T1')).toHaveCount(0)

  await handle('REQ-001')
  const req = row('REQ-001')
  await expect(req).toContainText('支持热敏纸')
  await req.getByTestId('quick-phase').click()
  await dialog(page, 'REQ-001 · 转开发').getByRole('button', { name: '转开发' }).click()
  await expect(req.getByTestId('quick-phase')).toHaveText('提测')
  await req.getByTestId('quick-phase').click()
  await dialog(page, 'REQ-001 · 提测').getByRole('button', { name: '提测' }).click()
  await req.getByTestId('handoff-start').click()
  await req.getByTestId('handoff-return').click()
  const back = dialog(page, '退回开发')
  await back.locator('textarea').fill('标题换行，' + '长标题打印时不能遮住金额'.repeat(22))
  await back.getByRole('button', { name: '退回开发' }).click()
  await expect(req.getByTestId('handoff-submit')).toHaveText('重新提测')
  await req.getByRole('button', { name: '收起', exact: true }).click()
  await expect(req).toContainText('退回原因：标题换行')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  )
  await expect(req.getByRole('button', { name: '处理', exact: true })).toBeInViewport()
  await expect(req).toHaveCount(1)
  await expect(page).toHaveURL(/\/my\?/)
  await page.getByRole('button', { name: '我的已办' }).click()
  await expect(issue).toContainText('处理 2 次')
  await expect(issue).toContainText('已关闭')
  await expect(issue).not.toContainText('当前处理人')
  await expect(req).toContainText('上次操作：已退回')
  await expect(req).toContainText('当前处理人：')
  await expect(req).toContainText('已退回')
  await expect(page.locator('[data-work-code]')).toHaveCount(3)
  await page.getByRole('button', { name: '我发起的' }).click()
  await expect(issue).not.toContainText('处理 2 次')
  await expect(page.locator('[data-work-code]')).toHaveCount(3)
})
