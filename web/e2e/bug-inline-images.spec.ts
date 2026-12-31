import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId } from './support'

test('edit a bug with a direct attachment image link and preserve the original URL', async ({
  page,
}, info) => {
  const code = projectCode('b', runId(info.config.metadata) + 'legacy')
  const path = '/projects/' + code
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '青松书店')
  const data = { title: '库存显示不全', severity: 2, priority: 1, kind: 'code' }
  const created = await page.request.post(`/api${path}/bugs`, { data })
  expect(created.ok(), await created.text()).toBeTruthy()
  const bug = (await created.json()) as { id: string; code: string; rowVersion: number }
  const files = `/api${path}/attachments`
  const upload = await page.request.post(files, {
    headers: { 'X-Guanka-Upload': '1' },
    multipart: {
      objectType: 'bug',
      objectId: bug.id,
      file: { name: 'legacy.png', mimeType: 'image/png', buffer: await page.screenshot() },
    },
  })
  expect(upload.ok(), await upload.text()).toBeTruthy()
  const src = files + '/' + ((await upload.json()) as { id: string }).id
  const steps = `![legacy.png](${src})`
  const detail = `${path}/bugs/${bug.code}`
  const updated = await page.request.patch('/api' + detail, {
    data: { ...data, steps, rowVersion: bug.rowVersion },
  })
  expect(updated.ok(), await updated.text()).toBeTruthy()
  await page.goto(detail)
  await expect(page.locator('.bug-steps img')).toHaveAttribute('src', src)
  await page.getByRole('button', { name: '编辑缺陷', exact: true }).click()
  const edit = dialog(page, '编辑缺陷')
  const image = edit.locator('#bug-steps .body-image img')
  await expect(image).toHaveAttribute('src', src)
  await expect
    .poll(() => image.evaluate((el: HTMLImageElement) => el.naturalWidth))
    .toBeGreaterThan(0)
  await image.click()
  await expect(dialog(page, '图片预览')).toBeVisible()
  await page.keyboard.press('Escape')
  await edit.getByTestId('bug-title').fill('库存显示不完整')
  await edit.getByRole('button', { name: '保存', exact: true }).click()
  await expect(edit).toBeHidden()
  const saved = await page.request.get('/api' + detail)
  expect(await saved.json()).toMatchObject({ title: '库存显示不完整', steps })
})

test('inline bug screenshots survive edits, retries, ledger review, copying and conversion', async ({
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
  const checkImages = async (images: typeof photos) => {
    await expect(images).toHaveCount(2)
    await expect
      .poll(() =>
        images.evaluateAll(
          (items) => items.filter((el) => (el as HTMLImageElement).naturalWidth > 0).length,
        ),
      )
      .toBe(2)
  }
  await checkImages(photos)
  expect(uploads).toBe(2)
  await page.goto(path)
  const list = page.getByTestId('bug-list')
  await expect(list.getByTestId('bug-thumbnail')).toHaveCount(2)
  await expect(list).not.toContainText('#img-')
  await list.getByTestId('expand-bug').click()
  await expect(list.locator('.bug-steps img')).toHaveCount(2)
  await expect(list.locator('.bug-steps')).toContainText('查看文件')
  await expect(list).not.toContainText('#img-')
  const submit = async (name: string) => {
    const modal = dialog(page, name)
    await modal.locator('.overlay-foot').getByRole('button', { name, exact: true }).click()
    await expect(modal).toBeHidden()
  }
  await list.getByRole('button', { name: '复制缺陷' }).click()
  await submit('复制缺陷')
  await expect(page).toHaveURL(path + '/BUG-2')
  await expect(list).toBeHidden()
  await checkImages(photos)
  await page.getByTestId('detail-body').getByRole('button', { name: '转需求', exact: true }).click()
  await submit('转需求')
  await expect(page).toHaveURL('/projects/' + code + '/requirements/REQ-001')
  await expect(body).toBeHidden()
  const requirement = page.locator('.md-body')
  await expect(requirement.getByRole('link', { name: 'BUG-2' })).toHaveAttribute(
    'href',
    path + '/BUG-2',
  )
  await checkImages(requirement.locator('img'))
})
