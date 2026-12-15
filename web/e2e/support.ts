import { expect, type Page } from '@playwright/test'

export function runId(metadata: unknown): string {
  if (typeof metadata !== 'object' || metadata === null || !('runId' in metadata)) {
    throw new Error('missing e2e run id')
  }
  const value = metadata.runId
  if (typeof value !== 'string' || !/^[a-z0-9]+$/.test(value)) {
    throw new Error('missing e2e run id')
  }
  return value
}

export function projectCode(prefix: 'm' | 'b' | 'r' | 'f' | 'l' | 'p', id: string): string {
  const code = `${prefix}t${id}`
  if (!/^[a-z][a-z0-9-]{1,31}$/.test(code)) throw new Error(`project code ${code} is not valid`)
  return code
}

export function side(page: Page) {
  return page.getByRole('navigation', { name: '主导航' })
}

export function dialog(page: Page, name: string) {
  return page.getByRole('dialog', { name, exact: true })
}

export function detail(page: Page, label: string) {
  return page
    .locator('dt', { hasText: new RegExp(`^${label}$`) })
    .locator('xpath=following-sibling::dd[1]')
}

async function openDialog(page: Page, name: string) {
  await page.getByRole('button', { name, exact: true }).first().click()
  const sheet = dialog(page, name)
  await expect(sheet).toBeVisible()
  return sheet
}

export async function login(page: Page, email: string, password: string) {
  await page.goto('/login')
  await page.getByLabel('邮箱').fill(email)
  await page.getByLabel('密码').fill(password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page).not.toHaveURL(/\/login/)
}

export async function logout(page: Page, name: string) {
  await page.getByRole('button', { name, exact: true }).click()
  await page.getByRole('button', { name: '退出' }).click()
  await expect(page).toHaveURL(/\/login/)
}

export async function createProject(page: Page, code: string, name: string) {
  await side(page).getByRole('link', { name: '项目', exact: true }).click()
  const sheet = await openDialog(page, '新建项目')
  await sheet.getByLabel('编码').fill(code)
  await sheet.getByLabel('名称').fill(name)
  await expect(sheet.getByLabel('模板').locator('option:checked')).toHaveText('标准六阶段（中文）')
  await sheet.locator('.overlay-foot').getByRole('button', { name: '新建项目' }).click()
  await expect(page).toHaveURL(new RegExp(`/projects/${code}$`))
}

export async function createVersion(page: Page) {
  await side(page).getByRole('link', { name: '版本', exact: true }).click()
  const sheet = await openDialog(page, '建版本')
  await sheet.getByLabel('版本号').fill('v1')
  await sheet.getByLabel('范围').fill('第一版')
  await sheet.locator('.overlay-foot').getByRole('button', { name: '建版本' }).click()
  await expect(sheet).toBeHidden()
  await expect(page.getByRole('heading', { name: 'v1', exact: true })).toBeVisible()
}
