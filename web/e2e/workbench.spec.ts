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
  const ledger = `/projects/${project}/bugs?priority=3`
  await page.goto(ledger)
  const nav = page.locator('.side-nav')
  const desk = nav.getByRole('link', { name: '工作台', exact: true })
  await expect(nav.getByRole('link', { name: '任务', exact: true })).toHaveCount(0)
  await desk.click()
  await expect(page).toHaveURL('/my?project=' + project)
  await expect(page.getByTestId('project-switch')).toHaveText('青禾商店')
  await expect(nav.getByRole('link', { name: '需求', exact: true })).toHaveAttribute(
    'href',
    `/projects/${project}/requirements`,
  )
  await page.getByRole('button', { name: /^我的任务/ }).click()
  await expect(page.locator('[data-work-code]')).toHaveCount(1)
  await page.reload()
  await expect(page.getByTestId('project-switch')).toHaveText('青禾商店')
  await expect(page.locator('[data-work-code]')).toHaveCount(1)
  await page.getByRole('button', { name: '返回上一页' }).click()
  await expect(page).toHaveURL(ledger)
  await expect(page.getByTestId('filter-priority')).toHaveValue('3')
  await page.locator('a.brand').click()
  await expect(page).toHaveURL('/my?project=' + project)
  const row = (code: string) => page.locator('[data-work-code="' + code + '"]')
  const panel = page.getByTestId('work-panel')
  const active = page.locator('[data-work-code].chosen')
  const handle = async (code: string) => {
    await row(code).getByRole('button').click()
    await expect(active).toHaveAttribute('data-work-code', code)
    await expect(panel).toBeVisible()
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
  await expect(panel).toContainText('连续录入两次折扣')
  expect((await panel.boundingBox())!.x).toBeGreaterThan(
    (await issue.boundingBox())!.x + (await issue.boundingBox())!.width,
  )
  await page.screenshot({ path: info.outputPath('desk-open.png'), animations: 'disabled' })
  await panel.getByRole('button', { name: '解决', exact: true }).click()
  await dialog(page, '解决').getByRole('button', { name: '解决', exact: true }).click()
  await expect(issue).toContainText('待发布')
  await expect(active).toHaveAttribute('data-work-code', 'BUG-1')
  await expect(panel.getByRole('button', { name: '关闭', exact: true })).toHaveCount(0)
  await panel.getByRole('button', { name: '登记发布', exact: true }).click()
  await dialog(page, '登记发布').getByRole('button', { name: '登记发布' }).click()
  await expect(issue).toContainText('待验证')
  await expect(issue).toContainText('环境：集成环境')
  await page.getByRole('button', { name: '我发起的' }).click()
  await expect(issue).toContainText('当前处理人：')
  await expect(issue).toContainText(name)
  await expect(issue).toContainText('待验证')
  await expect(row('T1')).toContainText('当前处理人：')
  await expect(panel.getByRole('button', { name: '关闭', exact: true })).toHaveCount(0)
  const tabs = page.locator('.tab-strip')
  await expect
    .poll(() =>
      tabs.evaluate((bar) => {
        const button = bar.querySelector<HTMLElement>('[aria-pressed="true"]')!
        return (
          bar.style.getPropertyValue('--tab-x') === button.offsetLeft + 'px' &&
          bar.style.getPropertyValue('--tab-width') === button.offsetWidth + 'px'
        )
      }),
    )
    .toBe(true)
  if (process.env.E2E_SCREENSHOTS === '1')
    await page.screenshot({ path: '../bin/desk-tracking.png' })
  await page.getByRole('button', { name: /^我的待办/ }).click()
  await handle('BUG-1')
  await panel.getByRole('button', { name: '关闭', exact: true }).click()
  await dialog(page, '关闭').locator('button').filter({ hasText: '关闭' }).click()
  await expect(issue).toHaveCount(0)
  await expect(active).toHaveCount(1)

  await handle('T1')
  await expect(panel).toContainText('新旧账一致')
  await panel.locator('textarea').fill('已核对，无差异')
  await panel.getByRole('button', { name: '完成', exact: true }).click()
  await expect(row('T1')).toHaveCount(0)

  await expect(active).toHaveAttribute('data-work-code', 'REQ-001')
  const req = row('REQ-001')
  await expect(panel).toContainText('支持热敏纸')
  await panel.getByTestId('quick-phase').click()
  await dialog(page, 'REQ-001 · 转开发').getByRole('button', { name: '转开发' }).click()
  await expect(panel.getByTestId('quick-phase')).toHaveText('提测')
  await panel.getByTestId('quick-phase').click()
  await dialog(page, 'REQ-001 · 提测').getByRole('button', { name: '提测' }).click()
  await panel.getByTestId('handoff-start').click()
  await panel.getByTestId('handoff-return').click()
  const back = dialog(page, '退回开发')
  await back.locator('textarea').fill('标题换行，' + '长标题打印时不能遮住金额'.repeat(22))
  await back.getByRole('button', { name: '退回开发' }).click()
  await expect(panel.getByTestId('handoff-submit')).toHaveText('重新提测')
  await expect(page.getByText('REQ-001 已退回给 ' + name)).toBeVisible()
  await page.getByTestId('work-overview').click()
  await expect(page.getByRole('heading', { name: '我的最近动态' })).toBeVisible()
  await expect(req).toContainText('退回原因：标题换行')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  )
  await expect(req.getByRole('button', { name: '退款单支持打印' })).toBeInViewport()
  await expect(req).toHaveCount(1)
  await expect(page).toHaveURL(/\/my\?/)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.getByRole('button', { name: '我的已办' }).click()
  await expect(issue).toContainText('处理 2 次')
  await expect(issue).toContainText('已关闭')
  await expect(issue).not.toContainText('当前处理人')
  await expect(req).toContainText('上次操作：已退回')
  await expect(req).toContainText('当前处理人：')
  await expect(req).toContainText('已退回')
  await expect(page.locator('[data-work-code]')).toHaveCount(3)
  await handle('T1')
  await expect(panel).toContainText('已核对，无差异')
  await expect(panel.locator('textarea')).toHaveCount(0)
  await expect(page.locator('.desk-content')).toHaveCSS('animation-name', 'none')
  expect(await tabs.evaluate((bar) => getComputedStyle(bar, '::before').transitionProperty)).toBe(
    'opacity',
  )
  await page.getByRole('button', { name: '我发起的' }).click()
  await expect(issue).not.toContainText('处理 2 次')
  await expect(page.locator('[data-work-code]')).toHaveCount(3)
  await page.getByRole('button', { name: '任务', exact: true }).click()
  await expect(page.locator('[data-work-code]')).toHaveCount(1)
  const filtered = new URL(page.url())
  await page.getByRole('link', { name: '查看原单' }).click()
  await expect(page).toHaveURL(/\/tasks\//)
  await expect(desk).toHaveAttribute('href', filtered.pathname + filtered.search)
  await page.getByRole('link', { name: '返回工作台' }).click()
  await expect(page).toHaveURL(filtered.href)
  await expect(row('T1')).toBeVisible()
  await expect(page.locator('[data-work-code]')).toHaveCount(1)
})
