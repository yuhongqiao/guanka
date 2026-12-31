import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { login, runId } from './support'

test('register without email, get a session immediately, and sign back in by username', async ({
  page,
  browser,
}, info) => {
  const username = 'lin.' + runId(info.config.metadata)
  const password = 'sample-secret-42'
  await login(page, adminEmail, adminPassword)
  await page.goto('/admin/settings?section=signup')
  await page.getByLabel('允许自助注册').check()
  const save = page.waitForResponse(
    (r) => r.url().endsWith('/api/admin/settings/signup') && r.request().method() === 'PUT',
  )
  await page.getByRole('button', { name: '保存', exact: true }).click()
  expect((await save).ok()).toBeTruthy()
  const client = await browser.newContext({
    locale: 'zh-CN',
    viewport: { width: 1440, height: 900 },
  })
  try {
    const fresh = await client.newPage()
    await fresh.goto('/login')
    await fresh.getByRole('link', { name: '注册账号' }).click()
    await fresh.getByLabel('姓名').fill('林夏')
    await fresh.getByLabel('登录名', { exact: true }).fill(username)
    await expect(fresh.getByLabel('邮箱（选填）')).not.toHaveAttribute('required')
    await fresh.screenshot({ path: info.outputPath('signup.png'), animations: 'disabled' })
    await fresh.getByLabel('密码', { exact: true }).fill(password)
    await fresh.getByLabel('再输入一次密码').fill(password)
    await fresh.getByRole('button', { name: '注册并登录' }).click()
    await expect(fresh).toHaveURL(/\/projects$/)
    const me = await fresh.request.get('/api/auth/me')
    expect(await me.json()).toMatchObject({
      name: '林夏',
      username,
      email: '',
      isAdmin: false,
      globalRole: 'user',
      mustChangePassword: false,
    })
    await client.clearCookies()
    await login(fresh, username.toUpperCase(), password)
    await expect(fresh).toHaveURL(/\/my$/)
  } finally {
    await client.close()
    const restored = await page.request.put('/api/admin/settings/signup', {
      data: { allowSignup: false, emailDomains: [] },
    })
    expect(restored.ok()).toBeTruthy()
  }
})
