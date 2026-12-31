import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, login, projectCode, runId } from './support'

test('personal bell pushes only new items and synchronizes read receipts', async ({
  page,
  browser,
}, info) => {
  const id = runId(info.config.metadata)
  const code = projectCode('b', id + 'n')
  const username = 'yan.' + id
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '青禾商城')
  const { unread } = await (await page.request.get('/api/notifications')).json()
  const signup = (allowSignup: boolean) =>
    page.request.put('/api/admin/settings/signup', { data: { allowSignup, emailDomains: [] } })
  const client = await browser.newContext({
    locale: 'zh-CN',
    viewport: { width: 1440, height: 900 },
  })
  try {
    expect((await signup(true)).ok()).toBeTruthy()
    const dev = await client.newPage()
    const account = await dev.request.post('/api/auth/register', {
      data: { name: '严晓', username, password: 'test-password-42' },
    })
    expect(account.ok(), await account.text()).toBeTruthy()
    const { id: userId } = await account.json()
    const base = '/api/projects/' + code
    const member = await page.request.post(base + '/members', {
      data: { username, role: 'developer' },
    })
    expect(member.ok(), await member.text()).toBeTruthy()
    await dev.goto('/projects/' + code + '/bugs')
    const bell = dev.getByRole('button', { name: /^通知/ })
    await expect(bell).toBeVisible()
    const tabs = []
    for (let i = 0; i < 6; i++) {
      const tab = await client.newPage()
      tabs.push(tab)
      await tab.goto('/my', { timeout: 6000 })
      await expect(tab.getByRole('button', { name: /^通知/ })).toBeVisible()
    }
    const report = async (title: string) => {
      const res = await page.request.post(base + '/bugs', {
        data: {
          userId,
          title,
          steps: '不应进入提醒的正文',
          kind: 'code',
          severity: 2,
          priority: 1,
        },
      })
      expect(res.ok(), await res.text()).toBeTruthy()
    }
    await report('结算页修改优惠券后应付金额未更新')
    await expect(dev.getByRole('status').filter({ hasText: '缺陷已指派给你' })).toBeVisible()
    for (const tab of tabs) {
      await expect(tab.getByRole('button', { name: /^通知/ })).toHaveText('1')
      await expect(tab.locator('[data-work-code="BUG-1"]')).toHaveCount(1)
      await tab.close()
    }
    await expect(bell).toHaveText('1')
    await dev.screenshot({ path: info.outputPath('push.png'), animations: 'disabled' })
    await report('导出订单明细时筛选的日期范围丢失')
    await expect(bell).toHaveText('2')
    await dev.reload()
    await expect(bell).toHaveText('2')
    await expect(dev.getByRole('status').filter({ hasText: '缺陷已指派给你' })).toHaveCount(0)
    await bell.click()
    const panel = dev.getByRole('region', { name: '站内消息' })
    await expect(panel.getByText('缺陷已指派给你')).toHaveCount(2)
    await expect(panel).not.toContainText('不应进入提醒的正文')
    await dev.screenshot({ path: info.outputPath('bell.png'), animations: 'disabled' })
    await panel.getByRole('button', { name: '标为已读' }).first().click()
    await expect(bell).toHaveText('1')
    await panel.getByRole('button', { name: /未读/ }).click()
    await expect(panel.getByText('缺陷已指派给你')).toHaveCount(1)
    await dev.route(
      '**/api/notifications/read',
      (route) => route.fulfill({ status: 503, json: {} }),
      { times: 1 },
    )
    await panel.getByRole('link', { name: /优惠券/ }).click()
    await expect(panel.getByRole('alert')).toContainText('标记已读失败')
    await expect(bell).toHaveText('1')
    await panel.getByRole('link', { name: /优惠券/ }).click()
    await expect(dev).toHaveURL(new RegExp('/bugs/BUG-1$'))
    await expect(bell).toHaveText('')
    const other = await client.newPage()
    await other.goto('/notifications')
    await report('提交后按钮一直处于加载状态')
    await expect(bell).toHaveText('1')
    await other.getByRole('button', { name: '全部已读' }).click()
    await expect(bell).toHaveText('')
    await dev.reload()
    await bell.click()
    await panel.getByRole('link', { name: '查看全部消息' }).click()
    await expect(dev).toHaveURL(/\/notifications$/)
    await expect(panel.getByText('缺陷已指派给你')).toHaveCount(3)
    await expect(panel.getByRole('button', { name: '全部已读' })).toBeDisabled()
    await expect(page.getByRole('button', { name: /^通知/ })).toHaveText(
      unread ? String(unread) : '',
    )
    await other.goto('/my')
    const queue = other.locator('[data-work-code]')
    await expect(queue).toHaveCount(3)
    const admin = await (await page.request.get('/api/auth/me')).json()
    const moved = await page.request.post(base + '/bugs/BUG-1/assign', {
      data: { userId: admin.id, rowVersion: 1 },
    })
    expect(moved.ok(), await moved.text()).toBeTruthy()
    await expect(queue).toHaveCount(2)
    await expect(other.locator('[data-work-code="BUG-1"]')).toHaveCount(0)
    await expect(other.getByRole('button', { name: /^通知/ })).toHaveText('')
  } finally {
    await client.close()
    await signup(false)
  }
})
