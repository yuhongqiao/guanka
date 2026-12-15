import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId } from './support'

test('inline bug screenshots stay with the steps on save, edit, retry and ledger review', async ({
  page,
}, info) => {
  const code = projectCode('b', runId(info.config.metadata) + 'img')
  const path = '/projects/' + code + '/bugs'
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '松林书屋')
  await page.goto(path)
  await page.getByRole('button', { name: '提缺陷', exact: true }).first().click()
  const sheet = dialog(page, '提缺陷')
  await sheet.getByTestId('bug-title').fill('导出报表为空')
  const steps = sheet.getByLabel('重现步骤')
  await steps.fill('点击导出')
  await steps.press('End')
  const shot = await sheet.locator('#bug-severity').screenshot({ animations: 'disabled' })
  await steps.evaluate((el, base64) => {
    const clipboardData = new DataTransfer()
    const bytes = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))
    clipboardData.items.add(new File([bytes], '界面.png', { type: 'image/png' }))
    el.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData, cancelable: true, bubbles: true }),
    )
  }, shot.toString('base64'))
  await expect(steps.locator('.body-image img')).toHaveCount(1)
  await expect(sheet.getByTestId('staged-image')).toHaveCount(0)
  await sheet.getByRole('button', { name: '加粗' }).click()
  await page.keyboard.insertText('查看文件')
  await sheet.getByLabel('实际结果').fill('只有表头')
  await sheet.getByLabel('预期结果').fill('包含交易明细')
  await sheet.screenshot({ path: info.outputPath('bug-editor.png'), animations: 'disabled' })
  await sheet.getByTestId('bug-save').click()
  await sheet.getByRole('link', { name: /打开详情/ }).click()
  const body = page.locator('.bug-steps')
  const photos = body.locator('img')
  await expect(body).toContainText('只有表头')
  await expect(body.locator('strong')).toContainText(['查看文件'])
  await expect(photos).toHaveCount(1)
  await photos.first().click()
  await expect(dialog(page, '图片预览')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '编辑缺陷', exact: true }).click()
  const edit = dialog(page, '编辑缺陷')
  const editor = edit.locator('#bug-steps')
  await expect(editor).toBeVisible()
  await expect(editor.locator('.body-image img')).toHaveCount(1)
  await edit.getByRole('button', { name: '放大编辑区' }).click()
  await expect(editor.locator('.body-image img')).toHaveCount(1)
  await edit.getByRole('button', { name: '还原编辑区' }).click()
  await editor.press('ControlOrMeta+End')
  await edit
    .locator('.body-editor input[type=file]')
    .setInputFiles({ name: '文件.png', mimeType: 'image/png', buffer: shot })
  await expect(editor.locator('.body-image img')).toHaveCount(2)
  await edit.screenshot({ path: info.outputPath('bug-edit.png'), animations: 'disabled' })
  let uploads = 0
  await page.route('**/attachments', async (route) => {
    if (route.request().method() === 'POST' && ++uploads === 1)
      return route.fulfill({ status: 503, json: {} })
    return route.continue()
  })
  const save = edit.getByRole('button', { name: '保存', exact: true })
  await save.click()
  await expect(edit.getByRole('alert')).toBeVisible()
  await expect(editor.locator('.body-image img')).toHaveCount(2)
  await save.click()
  await expect(edit).toBeHidden()
  await page.reload()
  await expect(photos).toHaveCount(2)
  await expect(body).toContainText('包含交易明细')
  await expect(body.locator('p')).toHaveText([
    '重现步骤',
    '点击导出查看文件',
    '预期结果',
    '包含交易明细',
    '实际结果',
    '只有表头',
  ])
  await expect
    .poll(() =>
      photos.evaluateAll((items) => items.every((el) => (el as HTMLImageElement).naturalWidth > 0)),
    )
    .toBe(true)
  expect(uploads).toBe(2)
  await page.goto(path)
  const list = page.getByTestId('bug-list')
  await expect(list.getByTestId('bug-thumbnail')).toHaveCount(2)
  await expect(list).not.toContainText('#img-')
  await list.getByTestId('expand-bug').click()
  await expect(list.locator('.bug-steps img')).toHaveCount(2)
  await expect(list.locator('.bug-steps')).toContainText('查看文件')
  await expect(list).not.toContainText('#img-')
})
