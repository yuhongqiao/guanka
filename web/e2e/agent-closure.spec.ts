import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool } from './mcp'
import { createProject, createVersion, detail, dialog, login, projectCode, runId } from './support'

test('delegate closures to one AI, review the result and revoke without reconnecting', async ({
  page,
}, info) => {
  const code = projectCode('b', runId(info.config.metadata) + 'c')
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '合计复核')
  await createVersion(page)
  const settings = '/projects/' + code + '/settings?tab=agents'
  await page.goto(settings)
  await page.locator('#agent-name').fill('复核助手')
  await page.getByRole('button', { name: '添加代理', exact: true }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()

  const task = (
    await callAgentTool(token, 'create_task', {
      version: 'v1',
      phase: 'requirement',
      name: '旧版计算',
    })
  ).structuredContent!
  const batch = { items: [{ ref: task.ref, rowVersion: task.rowVersion }], reason: '改用新版计算' }
  await expect(callAgentTool(token, 'batch_cancel_tasks', batch)).rejects.toThrow('FORBIDDEN')
  await page.getByRole('button', { name: '代理权限 · 0/26' }).click()
  const grant = dialog(page, '复核助手 · 代理权限')
  await grant.getByRole('checkbox', { name: /取消任务/ }).check()
  await grant.getByRole('checkbox', { name: /^关闭缺陷/ }).check()
  await grant.screenshot({ path: info.outputPath('grants.png'), animations: 'disabled' })
  await grant.getByRole('button', { name: '确认保存权限' }).click()
  await expect(page.getByRole('button', { name: '代理权限 · 2/26' })).toBeVisible()

  const preview = await callAgentTool(token, 'batch_cancel_tasks', batch)
  expect(preview.structuredContent?.committed).toBe(false)
  const commit = await callAgentTool(token, 'batch_cancel_tasks', {
    previewId: preview.structuredContent?.previewId,
    confirm: true,
  })
  expect(commit.structuredContent?.committed).toBe(true)
  const bug = (await callAgentTool(token, 'report_bug', { title: '金额精度' })).structuredContent!
  const resolved = (
    await callAgentTool(token, 'resolve_bug', {
      bug: bug.code,
      rowVersion: bug.rowVersion,
      resolution: 'fixed',
    })
  ).structuredContent!
  const input = { bug: bug.code, rowVersion: resolved.rowVersion, reason: '小数位回归通过' }
  await callAgentTool(token, 'close_bug', input)
  await page.goto('/projects/' + code + '/bugs/' + String(bug.code))
  await expect(detail(page, '状态')).toContainText('已关闭')
  await expect(detail(page, '关闭人')).toContainText('AI（复核助手·')
  await expect(page.getByText('小数位回归通过', { exact: false })).toBeVisible()
  await page.goto(settings)
  await page.getByRole('button', { name: '代理权限 · 2/26' }).click()
  await grant.getByRole('checkbox', { name: /^关闭缺陷/ }).uncheck()
  await grant.getByRole('button', { name: '确认保存权限' }).click()
  await expect(page.getByRole('button', { name: '代理权限 · 1/26' })).toBeVisible()
  await expect(callAgentTool(token, 'close_bug', input)).rejects.toThrow('FORBIDDEN')
})
