import { adminEmail, adminName, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool, toolCode } from './mcp'
import {
  createProject,
  createVersion,
  dialog,
  login,
  logout,
  projectCode,
  runId,
  side,
} from './support'

const initialPassword = 'north-wind-1942'
const nextPassword = 'south-wind-1942'

test('requirement gate from an agent request to a business approval', async ({ page }, info) => {
  const id = runId(info.config.metadata)
  const code = projectCode('m', id)
  const email = `lin.${id}@example.com`

  await login(page, adminEmail, adminPassword)
  await side(page).getByRole('link', { name: '用户', exact: true }).click()
  const userSheet = dialog(page, '添加用户')
  await page.getByRole('button', { name: '添加用户', exact: true }).first().click()
  await expect(userSheet).toBeVisible()
  await userSheet.getByLabel('姓名').fill('林夏')
  await userSheet.getByLabel('邮箱').fill(email)
  await userSheet.getByLabel('初始密码').fill(initialPassword)
  await userSheet.locator('.overlay-foot').getByRole('button', { name: '添加用户' }).click()
  await expect(userSheet.getByText(initialPassword)).toBeVisible()
  await userSheet.getByRole('button', { name: '完成' }).click()
  await expect(userSheet).toBeHidden()

  await createProject(page, code, '北境书店')
  await createVersion(page)

  await side(page).getByRole('link', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: '成员', exact: true }).click()
  const addMember = page.locator('form').filter({ has: page.locator('#member-email') })
  await addMember.getByLabel('邮箱').fill(email)
  await addMember.getByLabel('角色').selectOption({ label: '业务' })
  await addMember.getByRole('button', { name: '添加' }).click()
  await expect(page.getByRole('link', { name: '林夏' })).toBeVisible()

  await page.getByRole('button', { name: '阶段', exact: true }).click()
  const phase = page.locator('article').filter({
    has: page.getByRole('heading', { name: '需求', exact: true }),
  })
  await expect(phase.locator('#criteria-requirement')).not.toHaveValue('')
  await phase.getByRole('group', { name: '验收人' }).getByRole('checkbox', { name: '林夏' }).check()
  await phase.getByRole('button', { name: '保存' }).click()
  await expect(page.getByText('已保存')).toBeVisible()
  await page.reload()
  await expect(
    phase.getByRole('group', { name: '验收人' }).getByRole('checkbox', { name: '林夏' }),
  ).toBeChecked()

  await page.getByRole('button', { name: 'AI 代理', exact: true }).click()
  await page.getByLabel('名称').fill('北境助手')
  await expect(page.locator('#agent-role')).toHaveValue('developer')
  await expect(page.locator('#agent-owner')).not.toHaveValue('')
  await page.getByRole('button', { name: '添加代理' }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  expect(token).not.toBe('')
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()

  const created = await callAgentTool(token, 'create_requirement', {
    name: '按订单号查询退货进度',
    version: 'v1',
    acceptance: '顾客能按订单号查到退货进度',
  })
  const requirement = toolCode(created)
  expect(requirement).toBe('REQ-001')
  await callAgentTool(token, 'request_review', {
    version: 'v1',
    phase: 'requirement',
    selfCheck: '已自查',
    items: [{ requirement }],
  })

  await logout(page, adminName)
  await login(page, email, initialPassword)
  await expect(page).toHaveURL(/\/profile/)
  await page.getByLabel('当前密码', { exact: true }).fill(initialPassword)
  await page.getByLabel('新密码', { exact: true }).fill(nextPassword)
  await page.getByLabel('确认新密码', { exact: true }).fill(nextPassword)
  await page.getByRole('button', { name: '修改密码' }).click()
  await expect(page).toHaveURL(/\/my/)

  await page.getByRole('button', { name: /待我验收/ }).click()
  await page.getByRole('link', { name: /需求关验收/ }).click()
  await page.getByTestId('mark-all-pass').click()
  await page
    .getByRole('group', { name: '结论', exact: true })
    .getByRole('radio', { name: '通过', exact: true })
    .check()
  await page.getByRole('button', { name: '提交验收意见' }).click()
  await page.getByRole('alertdialog').getByTestId('confirm-action').click()
  await expect(page.getByTestId('mark-all-pass')).toBeHidden()

  await side(page).getByRole('link', { name: '看板', exact: true }).click()
  const cell = page.getByTestId(`cell-${requirement}-requirement`)
  await expect(cell.locator('.sr-only')).toHaveText('需求 已通过')
  const gate = page.getByTestId('gate-requirement')
  await expect(gate.locator('.status .sr-only')).toHaveText('已通过')
  await expect(gate).toContainText('已通过 1/1')
})
