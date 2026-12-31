import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool } from './mcp'
import { createProject, dialog, login, projectCode, runId } from './support'

test('delegate deletion by object, then revoke it on the same agent session', async ({
  page,
}, info) => {
  const code = projectCode('p', runId(info.config.metadata) + 'ops')
  await page.setViewportSize({ width: 1280, height: 800 })
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '代理授权核对')
  await page.goto('/projects/' + code + '/settings?tab=agents')
  await page.locator('#agent-name').fill('项目助手')
  await page.getByRole('button', { name: '添加代理', exact: true }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()
  const call = (name: string, args: Record<string, unknown> = {}) =>
    callAgentTool(token, name, args)
  const module = async (name: string) => {
    const item = (await call('create_bug_module', { name })).structuredContent!
    return { id: item.id, rowVersion: item.rowVersion, confirm: true }
  }
  const a = await module('待清理')
  await expect(call('delete_bug_module', a)).rejects.toThrow('FORBIDDEN')
  const permissions = page.getByRole('button', { name: /代理权限 · / })
  await permissions.click()
  const panel = dialog(page, '项目助手 · 代理权限')
  const danger = panel.getByRole('button', { name: /删除与停用/ })
  const save = panel.getByRole('button', { name: '确认保存权限' })
  const deletion = panel.getByRole('checkbox', { name: /^删除缺陷模块/ })
  const groups = panel.getByRole('checkbox', { name: /^全选/ })
  const setup = panel.getByRole('checkbox', { name: '全选项目与计划' })
  const selected = panel.locator('input[name]:checked')
  await expect(panel.locator('input[type=checkbox][name]')).toHaveCount(17)
  await expect(groups).toHaveCount(3)
  await setup.check()
  await expect(selected).toHaveCount(6)
  await expect(panel).toContainText('已更改 6 项')
  await expect(panel.getByRole('checkbox', { name: /^关闭与重开需求/ })).not.toBeChecked()
  await panel.getByRole('checkbox', { name: /^管理版本/ }).uncheck()
  await expect(setup).toHaveJSProperty('indeterminate', true)
  await expect(panel.getByRole('checkbox', { name: /^维护部门/ })).toBeInViewport()
  await expect(save).toBeInViewport()
  await panel.screenshot({ path: info.outputPath('operations.png'), animations: 'disabled' })
  await setup.click()
  await expect(selected).toHaveCount(6)
  await setup.uncheck()
  await expect(selected).toHaveCount(0)
  await expect(save).toBeDisabled()
  await danger.click()
  await expect(groups).toHaveCount(0)
  await expect(panel.getByRole('checkbox')).toHaveCount(9)
  await expect(panel.getByRole('checkbox', { name: /^删除与恢复需求/ })).not.toBeChecked()
  await expect(panel.getByRole('checkbox', { checked: true })).toHaveCount(0)
  await expect(panel.getByRole('checkbox', { name: /^停用系统账号/ })).toBeEnabled()
  await deletion.check()
  await expect(panel.getByRole('checkbox', { checked: true })).toHaveCount(1)
  await expect(save).toBeInViewport()
  await expect(panel).toContainText('将新增 1 项删除或停用权限')
  await panel.screenshot({ path: info.outputPath('deletions.png'), animations: 'disabled' })
  await save.click()
  await expect(permissions).toContainText('1/26')
  await expect(page.getByText('已配置 1 项，当前生效 1 项')).toBeVisible()
  expect((await call('get_agent_permissions')).structuredContent).toMatchObject({
    deleteBugModules: true,
    deleteBugs: false,
    deleteRequirements: false,
    closeRequirements: false,
    disableUsers: false,
    deleteAttachments: false,
  })
  expect((await call('delete_bug_module', a)).structuredContent?.deleted).toBe(true)
  const b = await module('保留')
  const setStatus = async (status: 'paused' | 'active') => {
    const response = await page.request.patch('/api/projects/' + code, { data: { status } })
    expect(response.ok()).toBe(true)
    await page.reload()
  }
  await setStatus('paused')
  await expect(page.getByText('已配置 1 项，当前生效 0 项')).toBeVisible()
  await permissions.click()
  await expect(groups).toHaveCount(3)
  for (const group of await groups.all()) await expect(group).toBeDisabled()
  await danger.click()
  await expect(deletion).toBeDisabled()
  await expect(deletion).toBeChecked()
  await expect(panel.getByText('未生效', { exact: true })).toHaveCount(1)
  await expect(save).toHaveCount(0)
  await panel.screenshot({ path: info.outputPath('inactive.png'), animations: 'disabled' })
  await setStatus('active')
  await expect(page.getByText('已配置 1 项，当前生效 1 项')).toBeVisible()
  await permissions.click()
  await danger.click()
  await expect(deletion).toBeChecked()
  await deletion.uncheck()
  await save.click()
  await expect(permissions).toContainText('0/26')
  await expect(call('delete_bug_module', b)).rejects.toThrow('FORBIDDEN')
  expect((await call('list_bug_modules')).structuredContent?.items).toMatchObject([
    { name: '保留' },
  ])

  const req = (await call('create_requirement', { name: '核对退款', pool: true }))
    .structuredContent!
  const target = { requirement: req.code, rowVersion: req.rowVersion }
  await expect(call('close_requirement', target)).rejects.toThrow('FORBIDDEN')
  const close = panel.getByRole('checkbox', { name: /^关闭与重开需求/ })
  await permissions.click()
  await close.check()
  await save.click()
  await expect(permissions).toContainText('1/26')
  await call('close_requirement', target)
  const closed = (await call('get_requirement', { requirement: req.code })).structuredContent!
    .requirement as { rowVersion: number; closedAt: string }
  expect(closed.closedAt).toBeTruthy()
  const remove = { requirement: req.code, rowVersion: closed.rowVersion, confirm: true }
  await expect(call('delete_requirement', remove)).rejects.toThrow('FORBIDDEN')
  await permissions.click()
  await close.uncheck()
  await danger.click()
  await panel.getByRole('checkbox', { name: /^删除与恢复需求/ }).check()
  await save.click()
  await expect(panel).toBeHidden()
  await expect(call('reopen_requirement', remove)).rejects.toThrow('FORBIDDEN')
  await call('delete_requirement', remove)
  await page.goto('/projects/' + code + '/requirements?state=trash')
  const row = page.locator('table.list-table tbody').filter({ hasText: '核对退款' })
  await expect(row).toContainText('恢复到：已关闭')
  await expect(row.getByRole('button', { name: '恢复需求 REQ-001' })).toBeVisible()
})
