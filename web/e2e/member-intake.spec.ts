import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool } from './mcp'
import { createProject, dialog, login, projectCode, runId } from './support'

test('grant, onboard with MCP and import a CSV without duplicating an existing member', async ({
  page,
}, info) => {
  const id = runId(info.config.metadata)
  const code = projectCode('m', id + 'o')
  const mail = 'mei-' + id + '@example.com'
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '青禾工作室')
  await page.goto('/projects/' + code + '/settings?tab=agents')
  await page.locator('#agent-name').fill('团队助手')
  await page.getByRole('button', { name: '添加代理', exact: true }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()
  await page.getByRole('button', { name: '代理权限 · 0/26' }).click()
  const grant = dialog(page, '团队助手 · 代理权限')
  await grant.getByRole('checkbox', { name: /新建普通账号/ }).check()
  await grant.getByRole('checkbox', { name: /添加项目成员/ }).check()
  await grant.screenshot({ path: info.outputPath('grants.png'), animations: 'disabled' })
  await grant.getByRole('button', { name: '确认保存权限' }).click()
  await expect(page.getByRole('button', { name: '代理权限 · 2/26' })).toBeVisible()
  const preview = await callAgentTool(token, 'preview_member_import', {
    mode: 'onboard',
    people: [{ name: '李梅', email: mail, role: 'tester' }],
  })
  expect(preview.structuredContent?.count).toBe(1)
  const result = await callAgentTool(token, 'onboard_members', {
    previewId: preview.structuredContent?.previewId,
    confirm: true,
  })
  expect(result.structuredContent?.committed).toBe(true)
  await page.goto('/projects/' + code + '/settings?tab=members')
  await expect(page.getByText('1 个新账号待领取初始密码')).toBeVisible()
  await page.getByRole('button', { name: '批量添加成员' }).click()
  await page.locator('input[accept=".csv,.tsv,.txt"]').setInputFiles({
    name: 'people.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(
      '姓名,邮箱,部门,角色\n李梅,' +
        mail +
        ',,开发\n方林,lin-' +
        id +
        '@example.com,,开发\n小陈,,,测试',
    ),
  })
  await page.getByRole('button', { name: '核对名单' }).click()
  await expect(page.getByText('将添加 1 人 · 跳过 2 行')).toBeVisible()
  await expect(page.getByText('已是成员，保留原角色')).toBeVisible()
  expect((await page.locator('#member-email').boundingBox())!.width).toBeGreaterThan(200)
  const header = await page.getByRole('columnheader', { name: '处理方式' }).boundingBox()
  const first = await page.getByText('已是成员，保留原角色').boundingBox()
  expect(first!.y).toBeGreaterThanOrEqual(header!.y + header!.height - 1)
  await page.screenshot({ path: info.outputPath('preview.png'), animations: 'disabled' })
  await page.getByRole('button', { name: '确认添加 1 人' }).click()
  await expect(page.getByText('2 个新账号待领取初始密码')).toBeVisible()
  await expect(page.getByText('已添加 1 人 · 已跳过 2 行')).toBeVisible()
})
