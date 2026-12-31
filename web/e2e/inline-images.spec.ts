import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { createProject, dialog, login, projectCode, runId } from './support'

test('edit inline images, retry an interrupted upload and reload the article on desktop', async ({
  page,
}, info) => {
  const code = projectCode('r', runId(info.config.metadata) + 'img')
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '星海书店')
  await page.goto(`/projects/${code}/requirements`)
  const open = page.getByRole('button', { name: '登记需求', exact: true }).first()
  await open.click()
  const sheet = dialog(page, '登记需求')
  const body = sheet.locator('#req-body')
  await sheet.locator('#req-name').fill('财务对账支持按月筛选')
  await expect(body).toBeVisible()
  const size = (await body.boundingBox())!
  expect(size.width).toBeGreaterThan(900)
  expect(size.height).toBeGreaterThanOrEqual(350)
  await sheet.getByRole('button', { name: '放大编辑区' }).click()
  await expect.poll(async () => (await body.boundingBox())!.height).toBeGreaterThan(size.height)
  await sheet.getByRole('button', { name: '还原编辑区' }).click()
  await expect(sheet.getByTestId('req-save')).toBeInViewport({ ratio: 1 })
  await sheet.screenshot({ path: info.outputPath('writing.png'), animations: 'disabled' })
  const input = sheet.locator('.body-editor input[type=file]')
  const shot = await sheet.locator('.intake-properties').screenshot({ animations: 'disabled' })
  const file = { name: '截图.png', mimeType: 'image/png', buffer: shot }
  await input.setInputFiles(file)
  await expect(body.locator('.body-image img')).toHaveCount(1)
  await sheet.getByRole('button', { name: 'Markdown 源码' }).click()
  await expect(sheet.locator('#req-source-body')).toHaveValue(
    /^!\[截图\.png\]\(#img-[0-9a-f]{24}\)$/,
  )
  await sheet.getByRole('button', { name: 'Markdown 源码' }).click()
  await sheet.getByRole('button', { name: '从正文移除图片' }).click()
  await sheet.getByRole('button', { name: '插入用户故事模板' }).click()
  await expect(body).toContainText('用户角色')
  await body.fill('先选择月份。再导出。')
  await body.press('End')
  for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowLeft')
  expect(await body.evaluate(() => window.getSelection()?.anchorOffset)).toBe(6)
  const images = body.locator('.body-image img')
  await body.evaluate((el, base64) => {
    const clipboardData = new DataTransfer()
    const data = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))
    clipboardData.items.add(new File([data], '截图.png', { type: 'image/png' }))
    el.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData, cancelable: true, bubbles: true }),
    )
  }, shot.toString('base64'))
  await expect(images).toHaveCount(1)
  await page.keyboard.insertText('确认金额，')
  await expect(body).toContainText('先选择月份。确认金额，再导出。')
  await expect(sheet.getByTestId('staged-image')).toHaveCount(0)
  await sheet.getByRole('button', { name: '从正文移除图片' }).click()
  await expect(images).toHaveCount(0)
  await sheet.getByRole('button', { name: '撤销' }).click()
  await expect(images).toHaveCount(1)
  await body.evaluate((el) => {
    const selection = window.getSelection()!
    selection.selectAllChildren(el.querySelector('p')!)
    selection.collapseToEnd()
  })
  await body.press('Enter')
  const choose = page.waitForEvent('filechooser')
  await sheet.getByRole('button', { name: '插入图片' }).click()
  await (await choose).setFiles([file, file])
  await expect(images).toHaveCount(3)
  await sheet.getByRole('button', { name: '从正文移除图片' }).last().click()
  await expect(images).toHaveCount(2)
  await page.keyboard.press('Escape')
  await open.click()
  await expect(images).toHaveCount(2)
  await images.first().click()
  await expect(dialog(page, '图片预览')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(sheet).toBeVisible()
  await sheet.screenshot({ path: info.outputPath('article.png'), animations: 'disabled' })
  let posts = 0
  let uploads = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/requirements')) posts++
  })
  await page.route('**/attachments', async (route) => {
    if (route.request().method() === 'POST' && ++uploads === 2)
      return route.fulfill({ status: 503, json: {} })
    return route.continue()
  })
  await sheet.getByTestId('req-save').click()
  await expect(sheet.getByRole('alert')).toBeVisible()
  await sheet.getByTestId('retry-files').click()
  await expect(sheet).toBeHidden()
  expect(posts).toBe(1)
  expect(uploads).toBe(3)
  await page.goto(`/projects/${code}/requirements/REQ-001`)
  const detail = page.locator('.md-body').first()
  const photos = detail.locator('img')
  await expect(photos).toHaveCount(2)
  await expect
    .poll(() =>
      photos.evaluateAll((imgs) => imgs.every((img) => (img as HTMLImageElement).naturalWidth > 0)),
    )
    .toBe(true)
  await expect(page.getByRole('tab', { name: '附件 2' })).toBeVisible()
  await expect(detail.locator('p')).toHaveText(['先选择月份。确认金额，再导出。', ''])
  expect(
    await photos.first().evaluate((el) => el.parentElement?.previousSibling?.textContent),
  ).toBe('先选择月份。')
  await photos.first().click()
  await expect(dialog(page, '图片预览')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '编辑需求', exact: true }).first().click()
  const edit = dialog(page, '编辑需求')
  const editor = edit.locator('#req-body')
  await expect(editor.locator('.body-image img')).toHaveCount(2)
  expect((await editor.boundingBox())!.width).toBeGreaterThan(900)
  await edit.screenshot({ path: info.outputPath('editing.png'), animations: 'disabled' })
  await editor.press('ControlOrMeta+End')
  await editor.press('Enter')
  await edit.getByRole('button', { name: '加粗' }).click()
  await page.keyboard.insertText('金额需复核')
  await expect(editor.locator('strong')).toHaveText('金额需复核')
  await editor.press('Enter')
  await editor.evaluate((el, base64) => {
    const dataTransfer = new DataTransfer()
    const data = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))
    dataTransfer.items.add(new File([data], '截图.png', { type: 'image/png' }))
    const rect = el.getBoundingClientRect()
    el.dispatchEvent(
      new DragEvent('drop', {
        clientX: rect.left + 18,
        clientY: rect.top + 12,
        dataTransfer,
        cancelable: true,
        bubbles: true,
      }),
    )
  }, shot.toString('base64'))
  await expect(editor.locator('.body-image img')).toHaveCount(3)
  await edit.getByRole('button', { name: '保存', exact: true }).click()
  await expect(edit).toBeHidden()
  await page.reload()
  await expect(photos).toHaveCount(3)
  await expect(detail.locator('strong')).toHaveText('金额需复核')
  await expect(page.getByRole('tab', { name: '附件 3' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('saved.png'), animations: 'disabled' })
})

test('a missing editor bundle still allows writing and saving a requirement', async ({
  page,
}, info) => {
  const code = projectCode('r', runId(info.config.metadata) + 'plain')
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.route('**/assets/RequirementEditor-*.js', (route) => route.abort())
  await login(page, adminEmail, adminPassword)
  await createProject(page, code, '河畔书店')
  await page.goto('/projects/' + code + '/requirements')
  await page.getByRole('button', { name: '登记需求', exact: true }).first().click()
  const sheet = dialog(page, '登记需求')
  await sheet.getByLabel('名称').fill('按日导出')
  await expect(sheet.getByText(/富文本未加载/)).toBeVisible()
  await sheet.locator('textarea#req-body').fill('财务可以按日导出订单。')
  await sheet.getByLabel('验收标准').fill('导出订单数量准确')
  await expect(sheet.getByTestId('req-save')).toBeInViewport({ ratio: 1 })
  await sheet.screenshot({ path: info.outputPath('fallback.png'), animations: 'disabled' })
  await sheet.getByTestId('req-save').click()
  await expect(sheet).toBeHidden()
  await page.getByRole('link', { name: 'REQ-001', exact: true }).click()
  await expect(page).toHaveURL(/requirements\/REQ-001$/)
  await expect(page.locator('.req-acceptance')).toContainText('导出订单数量准确')
  await expect(page.locator('.md-body').first()).toContainText('财务可以按日导出订单。')
})
