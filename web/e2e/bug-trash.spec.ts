import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId } from './support'

test('confirms deletion in the ledger and detail, then restores the same bug', async ({
  page,
}, info) => {
  const code = `${projectCode('b', runId(info.config.metadata))}t`
  const path = `/projects/${code}`
  await page.setViewportSize({ width: 1280, height: 820 })
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '青桐文具')
  const post = async (suffix: string, data: Record<string, unknown>) => {
    const res = await page.request.post(`/api${path}/${suffix}`, { data })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await post('requirements', { name: '记录进货单', pool: true })
  const title = '进货记录重复'
  await post('bugs', { title, requirement: 'REQ-001', severity: 1 })
  await post('comments', { target: 'bug:BUG-1', body: '请核对来源' })
  await page.goto(`${path}/bugs?requirement=REQ-001&sort=number&order=desc`)
  const list = page.getByTestId('bug-list')
  const ledger = page.url()
  const remove = dialog(page, '删除缺陷')
  const confirmDelete = remove.locator('.overlay-foot').getByRole('button', { name: '删除缺陷' })
  const trash = page.getByRole('tab', { name: '回收站' })
  const recover = async (original: string) => {
    await trash.click()
    const table = page.getByTestId('bug-trash')
    await expect(table).toContainText(title)
    await expect(table.getByTestId('delete-bug')).toHaveCount(0)
    await table.getByRole('button', { name: '恢复缺陷' }).click()
    await dialog(page, '恢复缺陷')
      .locator('.overlay-foot')
      .getByRole('button', { name: '恢复缺陷' })
      .click()
    await expect(page.getByText('回收站是空的。')).toBeVisible()
    await page.getByRole('button', { name: '返回原列表' }).click()
    await expect(page).toHaveURL(original)
    await expect(list).toContainText('请核对来源')
  }
  await list.getByTestId('delete-bug').click()
  await expect(remove).toContainText('BUG-1')
  await expect(remove).toContainText(title)
  await page.screenshot({ path: info.outputPath('confirm.png'), animations: 'disabled' })
  await remove.getByRole('button', { name: '取消' }).click()
  await expect(list).toContainText(title)
  await list.getByTestId('delete-bug').click()
  await confirmDelete.click()
  await expect(list).toHaveCount(0)
  await expect(page).toHaveURL(ledger)
  await recover(ledger)
  await post('bugs/BUG-1/resolve', { resolution: 'fixed', rowVersion: 3 })
  await post('bugs/BUG-1/close', { rowVersion: 4 })
  await page.goto(`${path}/bugs?status=closed&requirement=REQ-001`)
  const closed = page.url()
  await list.getByRole('link', { name: title }).click()
  await page.locator('.work-detail').getByTestId('delete-bug').click()
  await confirmDelete.click()
  await expect(page).toHaveURL(closed)
  await expect(page.getByText('没有符合条件的缺陷。')).toBeVisible()
  await page.setViewportSize({ width: 1440, height: 900 })
  await trash.click()
  await expect(page.getByTestId('bug-trash')).toContainText('已关闭')
  await page.reload()
  await expect(page.getByTestId('bug-trash')).toContainText(title)
  await page.screenshot({ path: info.outputPath('trash.png'), animations: 'disabled' })
  await recover(closed)
  await expect(list).toContainText('已关闭')
  await page.goto(`${path}/requirements`)
  await expect(page.getByTestId('linked-bugs')).toHaveText(/0\s*\/\s*1/)
})
