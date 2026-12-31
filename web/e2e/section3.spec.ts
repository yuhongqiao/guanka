import { mkdir, readdir, readFile, stat } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { deflateSync } from 'node:zlib'
import type { Browser, BrowserContext, Locator, Page } from '@playwright/test'
import { adminEmail, adminPassword } from './env'
import { expect, test } from './fixtures'
import { callAgentTool, toolData } from './mcp'
import { createProject, detail, dialog, login, projectCode, runId, side } from './support'

const initialPassword = 'cedar-path-1942'
const nextPassword = 'cedar-path-2042'
const projectName = '北麓会员'
const queryEvidence = 'go test ./internal/points 通过。提交 a1b2c3d。'
const redeemEvidence = '兑换接口返回券码。提交 a1b2c3d。'
const shortfallEvidence = '不足时页面写出原因。提交 a1b2c3d。'
const testSecret = 'beilu-test-1001'
const shotDir = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '../../docs/4_开发/截图/2026-12-04-第三节流程',
)

const planDates: Record<string, string> = {
  需求: '2026-12-05',
  原型: '2026-12-08',
  方案: '2026-12-10',
  开发: '2026-12-15',
  测试: '2026-12-17',
  上线: '2026-12-18',
}

let shot = 0

function crc32(data: Buffer): number {
  let crc = 0xffffffff
  for (const byte of data) {
    crc ^= byte
    for (let bit = 0; bit < 8; bit += 1) {
      crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1))
    }
  }
  return (crc ^ 0xffffffff) >>> 0
}

function pngChunk(type: string, data: Buffer): Buffer {
  const body = Buffer.concat([Buffer.from(type), data])
  const head = Buffer.alloc(4)
  head.writeUInt32BE(data.length)
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(body))
  return Buffer.concat([head, body, crc])
}

/** A tiny RGB PNG. The bytes are a real image, so the page can show it. */
function png(): Buffer {
  const width = 2
  const height = 2
  const raw = Buffer.alloc(height * (1 + width * 3))
  for (let y = 0; y < height; y += 1) {
    const row = y * (1 + width * 3)
    raw[row] = 0
    for (let x = 0; x < width; x += 1) {
      const pixel = row + 1 + x * 3
      raw[pixel] = 18
      raw[pixel + 1] = 92
      raw[pixel + 2] = 48
    }
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0)
  header.writeUInt32BE(height, 4)
  header[8] = 8
  header[9] = 2
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    pngChunk('IHDR', header),
    pngChunk('IDAT', deflateSync(raw)),
    pngChunk('IEND', Buffer.alloc(0)),
  ])
}

/** A stored zip. Names are ASCII and sit next to index.html, not in a folder. */
function zip(files: { name: string; data: Buffer }[]): Buffer {
  const locals: Buffer[] = []
  const centrals: Buffer[] = []
  let offset = 0
  for (const file of files) {
    const name = Buffer.from(file.name)
    const crc = crc32(file.data)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4)
    local.writeUInt16LE(0, 8)
    local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(file.data.length, 18)
    local.writeUInt32LE(file.data.length, 22)
    local.writeUInt16LE(name.length, 26)
    const packed = Buffer.concat([local, name, file.data])
    locals.push(packed)
    const central = Buffer.alloc(46)
    central.writeUInt32LE(0x02014b50, 0)
    central.writeUInt16LE(20, 4)
    central.writeUInt16LE(20, 6)
    central.writeUInt32LE(crc, 16)
    central.writeUInt32LE(file.data.length, 20)
    central.writeUInt32LE(file.data.length, 24)
    central.writeUInt16LE(name.length, 28)
    central.writeUInt32LE(offset, 42)
    centrals.push(Buffer.concat([central, name]))
    offset += packed.length
  }
  const directory = Buffer.concat(centrals)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(files.length, 8)
  end.writeUInt16LE(files.length, 10)
  end.writeUInt32LE(directory.length, 12)
  end.writeUInt32LE(offset, 16)
  return Buffer.concat([...locals, directory, end])
}

function asRecord(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('expected an object')
  }
  return value as Record<string, unknown>
}

function asList(value: unknown): unknown[] {
  if (!Array.isArray(value)) throw new Error('expected a list')
  return value
}

function textOf(value: unknown, key: string): string {
  const item = asRecord(value)[key]
  if (typeof item !== 'string' || item === '') throw new Error(`missing ${key}`)
  return item
}

function numberOf(value: unknown, key: string): number {
  const item = asRecord(value)[key]
  if (typeof item !== 'number') throw new Error(`missing ${key}`)
  return item
}

function recordsOf(value: unknown): Record<string, unknown>[] {
  const list = Array.isArray(value) ? value : asList(asRecord(value).items)
  return list.map((item) => asRecord(item))
}

async function agentData(token: string, name: string, args: Record<string, unknown>) {
  return toolData(await callAgentTool(token, name, args))
}

async function useLocale(page: Page, name: string, locale: 'en' | 'zh-CN') {
  await page.getByRole('button', { name, exact: true }).click()
  const next = locale === 'en' ? '语言 · English' : 'Language · 中文'
  await page.getByRole('button', { name: next, exact: true }).click()
  await expect(
    page.getByRole('navigation', { name: locale === 'en' ? 'Main' : '主导航' }),
  ).toBeVisible()
  await page.getByRole('heading', { level: 1 }).first().click()
  await expect(page.locator('details.menu[open]')).toHaveCount(0)
}

/** Names and mtimes under the screenshot directory. Missing directory is an empty stamp. */
async function shotStamp(): Promise<string> {
  try {
    const names = (await readdir(shotDir)).sort()
    const parts = await Promise.all(
      names.map(async (name) => {
        const info = await stat(resolve(shotDir, name))
        return `${name}:${info.size}:${info.mtimeMs}`
      }),
    )
    return parts.join('\n')
  } catch (error) {
    if (error instanceof Error && 'code' in error && error.code === 'ENOENT') return ''
    throw error
  }
}

/**
 * Writes a viewport JPEG only when E2E_SCREENSHOTS=1. A normal run leaves the tree clean.
 * Waits until requests are idle and the page fade has left only the current page,
 * scrolls to the top, and finishes CSS transitions in the shot.
 * Pass `below` only when the picture is content under the fold, and say so at the call.
 * An English picture switches the UI language and leaves the browser locale on zh-CN.
 */
async function shoot(page: Page, title: string, person?: string, below = false) {
  if (process.env.E2E_SCREENSHOTS !== '1') return
  if (person) await useLocale(page, person, 'en')
  // Notices stay in the language they were opened in and sit on top of the header buttons.
  await expect(page.locator('.toast')).toHaveCount(0)
  await page.waitForLoadState('networkidle')
  // Reduced motion still sets a 120ms opacity transition on every element, so Vue
  // keeps the leaving page in the document until that finishes. A fixed sleep is
  // not used: this returns as soon as one fully shown page remains.
  await page.waitForFunction(() => {
    const frames = document.querySelectorAll('.page-frame')
    const frame = frames[0]
    return frames.length === 1 && !!frame && getComputedStyle(frame).opacity === '1'
  })
  await page.evaluate((keep) => {
    if (!keep) window.scrollTo(0, 0)
    document.querySelector('.app-side')?.scrollTo(0, 0)
  }, below)
  shot += 1
  if (shot === 1) await mkdir(shotDir, { recursive: true })
  const name = `${String(shot).padStart(2, '0')}-${title}.jpg`
  await page.screenshot({
    path: resolve(shotDir, name),
    type: 'jpeg',
    quality: 80,
    animations: 'disabled',
  })
  if (person) await useLocale(page, person, 'zh-CN')
}

async function openPerson(browser: Browser, bag: BrowserContext[], email: string) {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    locale: 'zh-CN',
    ...(process.env.E2E_SCREENSHOTS === '1' ? { reducedMotion: 'reduce' as const } : {}),
  })
  bag.push(context)
  await context.addInitScript(() => {
    localStorage.setItem('guanka.locale', 'zh-CN')
  })
  const person = await context.newPage()
  await login(person, email, initialPassword)
  await expect(person).toHaveURL(/\/profile/)
  await person.getByLabel('当前密码', { exact: true }).fill(initialPassword)
  await person.getByLabel('新密码', { exact: true }).fill(nextPassword)
  await person.getByLabel('确认新密码', { exact: true }).fill(nextPassword)
  await person.getByRole('button', { name: '修改密码' }).click()
  await expect(person).toHaveURL(/\/my/)
  return person
}

async function addUser(
  page: Page,
  name: string,
  email: string,
  role: '管理层' | '普通用户',
  job: string,
) {
  await page.getByRole('button', { name: '添加用户', exact: true }).first().click()
  const sheet = dialog(page, '添加用户')
  await sheet.getByLabel('姓名').fill(name)
  await sheet.getByLabel('邮箱').fill(email)
  await sheet.getByLabel('初始密码').fill(initialPassword)
  await sheet.getByLabel('职位').fill(job)
  await sheet.getByLabel('部门').selectOption({ label: '会员运营' })
  await sheet.getByLabel('全局角色').selectOption({ label: role })
  await sheet.locator('.overlay-foot').getByRole('button', { name: '添加用户' }).click()
  await expect(sheet.getByText(initialPassword)).toBeVisible()
  await sheet.getByRole('button', { name: '完成' }).click()
  await expect(sheet).toBeHidden()
}

async function addMember(page: Page, email: string, role: string) {
  const form = page.locator('form').filter({ has: page.locator('#member-email') })
  await form.getByLabel('邮箱').fill(email)
  await form.getByLabel('角色').selectOption({ label: role })
  await form.getByRole('button', { name: '添加', exact: true }).click()
}

async function savePhase(page: Page, project: string, phase: string, article: Locator) {
  const saved = page.waitForResponse(
    (response) =>
      response.url().includes(`/api/projects/${project}/phases/${phase}`) &&
      response.request().method() === 'PUT' &&
      response.ok(),
  )
  await article.getByRole('button', { name: '保存', exact: true }).click()
  await saved
}

async function addAgent(page: Page, name: string, role: '开发' | '测试', owner: string) {
  await page.locator('#agent-name').fill(name)
  await page.locator('#agent-role').selectOption({ label: role })
  await page.locator('#agent-owner').selectOption({ label: owner })
  await page.getByRole('button', { name: '添加代理', exact: true }).click()
  const tokenDialog = dialog(page, '令牌只显示这一次')
  const token = (await tokenDialog.getByTestId('token-value').innerText()).trim()
  expect(token).not.toBe('')
  await tokenDialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(tokenDialog).toBeHidden()
  return token
}

async function startAll(token: string, phase: string, codes: string[]) {
  for (const requirement of codes) {
    await callAgentTool(token, 'start_phase', { requirement, phase })
  }
}

async function askReview(token: string, phase: string, selfCheck: string, codes: string[]) {
  const review = asRecord(
    await agentData(token, 'request_review', {
      version: 'v1.0',
      phase,
      selfCheck,
      items: codes.map((requirement) => ({ requirement })),
    }),
  )
  return textOf(review, 'id')
}

async function passReview(page: Page) {
  const form = page.locator('form').filter({
    has: page.getByRole('button', { name: '提交验收意见', exact: true }),
  })
  const groups = form.locator('fieldset')
  await expect(groups.first()).toBeVisible()
  const count = await groups.count()
  expect(count).toBeGreaterThan(1)
  for (let index = 0; index < count; index += 1) {
    const group = groups.nth(index)
    const legend = (await group.locator('legend').innerText()).trim()
    if (legend === '结论') continue
    // The pass control's value, not the label. "通过" also sits inside "不通过".
    const choice = group.locator('input[value="pass"]')
    await choice.click()
    await expect(choice).toBeChecked()
  }
  const verdict = form.locator('input[name="conclusion"][value="pass"]')
  await verdict.click()
  await expect(verdict).toBeChecked()
  const submit = form.getByRole('button', { name: '提交验收意见', exact: true })
  await expect(submit).toBeEnabled()
  await submit.click()
  await page.getByRole('alertdialog').getByTestId('confirm-action').click()
  await expect(form).toBeHidden()
}

async function expectPassed(page: Page, phase: string, label: string, codes: string[]) {
  await side(page).getByRole('link', { name: '看板', exact: true }).click()
  await expect(page).toHaveURL(/\/projects\/[^/?#]+\/?(?:[?#].*)?$/)
  // The board may already be open in this browser, still showing the page from before the vote.
  await page.reload()
  const gate = page.getByTestId(`gate-${phase}`)
  await expect(gate.locator('.status .sr-only')).toHaveText('已通过')
  await expect(gate).toContainText(`已通过 ${codes.length}/${codes.length}`)
  for (const code of codes) {
    await expect(page.getByTestId(`cell-${code}-${phase}`).locator('.sr-only')).toHaveText(
      `${label} 已通过`,
    )
  }
}

async function openReviewFromQueue(page: Page, link: RegExp) {
  await page.goto('/my')
  const metric = page.getByRole('button', { name: /待我验收/ })
  await expect(metric).toContainText(/[1-9]/)
  await metric.click()
  const item = page.getByRole('link', { name: link })
  await expect(item).toBeVisible()
  return item
}

async function createEnvironment(
  page: Page,
  name: string,
  purpose: 'test' | 'production',
  note: string,
) {
  await page.getByTestId('env-create').first().click()
  const sheet = dialog(page, '新建环境')
  await sheet.locator('#env-name').fill(name)
  await sheet.locator('#env-purpose').selectOption(purpose)
  await sheet
    .locator('#env-url')
    .fill(purpose === 'test' ? 'https://member.example.test' : 'https://member.example')
  await sheet.locator('#env-note').fill(note)
  await sheet.locator('.overlay-foot').getByRole('button', { name: '新建环境' }).click()
  await expect(sheet).toBeHidden()
}

test('a project goes from kickoff to delivery', async ({ page, browser }, info) => {
  test.setTimeout(600_000)
  const shots = process.env.E2E_SCREENSHOTS === '1'
  const beforeShots = shots ? '' : await shotStamp()
  const id = runId(info.config.metadata)
  const project = projectCode('f', id)
  const emails = {
    pm: `hezhou.${id}@example.com`,
    client: `linxia.${id}@example.com`,
    devLead: `yanchuan.${id}@example.com`,
    tester: `songhe.${id}@example.com`,
  }
  const contexts: BrowserContext[] = []
  const picture = png()
  const codes = ['REQ-001', 'REQ-002', 'REQ-003']

  try {
    let devToken = ''
    let testToken = ''
    const requirementIds = new Map<string, string>()
    const taskByReq = new Map<string, string>()
    let dependencyId = ''
    let runCode = ''
    let failCase = ''
    let bugCode = ''

    await test.step('立项', async () => {
      await login(page, adminEmail, adminPassword)
      await side(page).getByRole('link', { name: '部门', exact: true }).click()
      await page.getByRole('button', { name: '新建部门', exact: true }).first().click()
      const department = dialog(page, '新建部门')
      await department.locator('#department-name').fill('会员运营')
      await department.locator('.overlay-foot').getByRole('button', { name: '新建部门' }).click()
      await expect(dialog(page, '编辑部门')).toBeVisible()
      await dialog(page, '编辑部门').getByRole('button', { name: '取消', exact: true }).click()
      await expect(page.getByText('会员运营')).toBeVisible()

      await side(page).getByRole('link', { name: '用户', exact: true }).click()
      await addUser(page, '何舟', emails.pm, '管理层', '项目经理')
      await addUser(page, '林夏', emails.client, '普通用户', '甲方代表')
      await addUser(page, '严川', emails.devLead, '普通用户', '开发负责人')
      await addUser(page, '宋禾', emails.tester, '普通用户', '测试负责人')

      const pm = await openPerson(browser, contexts, emails.pm)
      const client = await openPerson(browser, contexts, emails.client)
      const devLead = await openPerson(browser, contexts, emails.devLead)
      const tester = await openPerson(browser, contexts, emails.tester)
      await createProject(pm, project, projectName)
      await side(pm).getByRole('link', { name: '项目', exact: true }).click()
      const listed = pm.getByRole('link', { name: /北麓会员/ })
      await expect(listed).toBeVisible()
      await shoot(pm, '项目列表')
      await listed.click()
      await expect(pm).toHaveURL(new RegExp(`/projects/${project}$`))

      await side(pm).getByRole('link', { name: '设置', exact: true }).click()
      await pm.getByRole('button', { name: '成员', exact: true }).click()
      await addMember(pm, emails.client, '业务')
      await expect(pm.getByRole('link', { name: '林夏', exact: true })).toBeVisible()
      await addMember(pm, emails.devLead, '开发')
      await expect(pm.getByRole('link', { name: '严川', exact: true })).toBeVisible()
      await addMember(pm, emails.tester, '测试')
      await expect(pm.getByRole('link', { name: '宋禾', exact: true })).toBeVisible()

      await pm.getByRole('button', { name: '阶段', exact: true }).click()
      const approvers: [string, string, string[]][] = [
        ['requirement', '需求', ['林夏']],
        ['prototype', '原型', ['林夏']],
        ['design', '方案', ['严川']],
        ['development', '开发', ['宋禾']],
        ['testing', '测试', ['林夏', '宋禾']],
        ['release', '上线', ['何舟']],
      ]
      for (const [phase, heading, names] of approvers) {
        const article = pm.locator('article').filter({
          has: pm.getByRole('heading', { name: heading, exact: true }),
        })
        await expect(article.locator(`#criteria-${phase}`)).not.toHaveValue('')
        if (phase === 'testing') await article.locator('#rule-testing').selectOption('all')
        const group = article.getByRole('group', { name: '验收人', exact: true })
        for (const name of names) await group.getByRole('checkbox', { name, exact: true }).check()
        await savePhase(pm, project, phase, article)
      }
      await pm.reload()
      for (const [, heading, names] of approvers) {
        const article = pm.locator('article').filter({
          has: pm.getByRole('heading', { name: heading, exact: true }),
        })
        const group = article.getByRole('group', { name: '验收人', exact: true })
        for (const name of names) {
          await expect(group.getByRole('checkbox', { name, exact: true })).toBeChecked()
        }
      }

      await side(pm).getByRole('link', { name: '版本', exact: true }).click()
      await pm.getByRole('button', { name: '建版本', exact: true }).first().click()
      const version = dialog(pm, '建版本')
      await version.getByLabel('版本号').fill('v1.0')
      await version.getByLabel('范围').fill('会员查询、兑换，和积分不足的说明')
      for (const [label, date] of Object.entries(planDates)) {
        await version.locator('label', { hasText: label }).locator('input').fill(date)
      }
      await version.locator('.overlay-foot').getByRole('button', { name: '建版本' }).click()
      await expect(version).toBeHidden()
      await expect(pm.getByRole('heading', { name: 'v1.0', exact: true })).toBeVisible()
      await expect(pm.getByText('2026-12-18')).toBeVisible()

      // Keep the pages for the later steps. The variables below are the same closures.
      await pm.goto(`/projects/${project}`)
      await client.goto(`/projects/${project}`)
      await devLead.goto(`/projects/${project}`)
      await tester.goto(`/projects/${project}`)
      info.attach('people', { body: 'contexts stay open', contentType: 'text/plain' })
    })

    // The people were opened inside the step. Re-find them from the contexts.
    const pm = contexts[0]?.pages()[0]
    const client = contexts[1]?.pages()[0]
    const devLead = contexts[2]?.pages()[0]
    const tester = contexts[3]?.pages()[0]
    if (!pm || !client || !devLead || !tester) throw new Error('a person context is missing')

    await test.step('接入已有项目', async () => {
      // This server has no repository to bind. Open the tab, leave it empty, and do not save.
      await side(pm).getByRole('link', { name: '设置', exact: true }).click()
      await pm.getByRole('button', { name: '仓库', exact: true }).click()
      await expect(pm.getByText('还没有绑定仓库。')).toBeVisible()
      await expect(pm.locator('#repo-url')).toHaveValue('')
    })

    await test.step('接入 AI', async () => {
      await pm.getByRole('button', { name: 'AI 代理', exact: true }).click()
      devToken = await addAgent(pm, '开发助手', '开发', '严川')
      testToken = await addAgent(pm, '测试助手', '测试', '宋禾')
      await callAgentTool(devToken, 'get_board', { version: 'v1.0' })
      await pm.reload()
      const devRow = pm.locator('li').filter({ hasText: '开发助手' })
      await expect(devRow).toContainText('Claude')
      await expect(devRow).toContainText('严川')
      await expect(devRow).toContainText('已连接')
      const testRow = pm.locator('li').filter({ hasText: '测试助手' })
      await expect(testRow).toContainText('宋禾')
      await expect(testRow).toContainText('等待第一次连接')
      await callAgentTool(testToken, 'get_board', { version: 'v1.0' })
      await pm.reload()
      await expect(pm.locator('li').filter({ hasText: '开发助手' })).toContainText('已连接')
      await expect(pm.locator('li').filter({ hasText: '测试助手' })).toContainText('已连接')
    })

    await test.step('需求', async () => {
      const drafts = [
        {
          name: '按会员号查询积分',
          body: '会员报出会员号，页面给出当前积分。',
          acceptance: '会员号能查出当前积分',
        },
        {
          name: '积分兑换优惠券',
          body: '会员用积分换一张券。',
          acceptance: '兑换成功后页面给出券码',
        },
      ]
      for (const draft of drafts) {
        const created = asRecord(
          await agentData(devToken, 'create_requirement', { ...draft, pool: true }),
        )
        requirementIds.set(textOf(created, 'code'), textOf(created, 'id'))
      }
      const supplement = asRecord(
        await agentData(devToken, 'create_requirement', {
          name: '积分不足时写出原因',
          pool: true,
          body: '查询结果里，积分不够要说明原因',
          acceptance: '积分不够兑换时，页面写出原因',
          related: 'REQ-001',
          relation: 'supplement',
          affectedDocs: ['requirements'],
        }),
      )
      requirementIds.set(textOf(supplement, 'code'), textOf(supplement, 'id'))
      expect([...requirementIds.keys()]).toEqual(codes)
      const supplementId = requirementIds.get('REQ-003')
      if (!supplementId) throw new Error('missing REQ-003')
      await callAgentTool(devToken, 'upload_attachment', {
        objectType: 'requirement',
        objectId: supplementId,
        filename: '积分不足.png',
        media: 'image/png',
        content: picture.toString('base64'),
      })

      await side(pm).getByRole('link', { name: '需求', exact: true }).click()
      await pm.getByRole('tab', { name: '待排期', exact: true }).click()
      const down = pm.getByRole('button', { name: '下移', exact: true })
      const firstRow = pm.locator('tbody tr').filter({ has: down }).first()
      await expect(firstRow.getByRole('link')).toHaveText('REQ-001')
      await firstRow.getByRole('button', { name: '下移', exact: true }).click()
      await expect(firstRow.getByRole('link')).toHaveText('REQ-002')
      await shoot(pm, '待排期')
      for (const code of codes) {
        await pm.getByRole('checkbox', { name: code, exact: true }).check()
      }
      await pm.getByRole('button', { name: '排进版本', exact: true }).click()
      const plan = dialog(pm, '排进版本')
      await plan.locator('#pool-version').selectOption('v1.0')
      await plan.locator('.overlay-foot').getByRole('button', { name: '排进版本' }).click()
      await expect(plan).toBeHidden()
      await expect(pm.getByRole('link', { name: 'REQ-001', exact: true })).toBeHidden()

      await pm.goto(`/projects/${project}/requirements/REQ-003`)
      const related = pm.locator('section').filter({
        has: pm.getByRole('heading', { name: '补充和变更', exact: true }),
      })
      await expect(related).toContainText('补充')
      await expect(related.getByRole('link', { name: 'REQ-001', exact: true })).toBeVisible()
      await shoot(pm, '需求详情')
      await pm.getByRole('tab', { name: /^附件/ }).click()
      await expect(pm.getByTestId('attachment-image')).toBeVisible()

      await side(pm).getByRole('link', { name: '看板', exact: true }).click()
      await expect(pm.getByRole('link', { name: 'REQ-001', exact: true })).toBeVisible()
      await expect(pm.getByRole('link', { name: 'REQ-003', exact: true })).toBeVisible()
      await shoot(pm, '看板-开始')

      await client.goto(`/projects/${project}/requirements/REQ-001`)
      await client.getByRole('tab', { name: /^讨论/ }).click()
      await client.getByLabel('评论').fill('确认：按会员号查询积分，这一版要做。')
      await client.getByRole('button', { name: '发送', exact: true }).click()
      await expect(client.getByText('确认：按会员号查询积分，这一版要做。')).toBeVisible()
    })

    await test.step('需求关', async () => {
      const reviewId = await askReview(devToken, 'requirement', '三条需求都进了这一版。', codes)
      const link = await openReviewFromQueue(client, /需求关验收/)
      await shoot(client, '工作台')
      await shoot(client, '工作台-en', '林夏')
      await link.click()
      await expect(client).toHaveURL(new RegExp(`/reviews/${reviewId}`))
      await expect(client.getByRole('heading', { name: /阶段验收/ })).toBeVisible()
      await shoot(client, '阶段验收-需求关')
      await passReview(client)
      const popupPromise = client.waitForEvent('popup')
      await client.getByTestId('review-export').click()
      const report = await popupPromise
      await expect(report).toHaveTitle(/验收单/)
      await expect(report.locator('body')).toContainText('REQ-001')
      await report.close()
      await client.locator('input[type=file]').setInputFiles({
        name: '验收单扫描件.png',
        mimeType: 'image/png',
        buffer: picture,
      })
      await expect(client.getByText('验收单扫描件.png')).toBeVisible()
      await expectPassed(pm, 'requirement', '需求', codes)
    })

    await test.step('原型关', async () => {
      await startAll(devToken, 'prototype', codes)
      const packaged = zip([
        {
          name: 'index.html',
          data: Buffer.from(
            '<!DOCTYPE html><html><head><link rel="stylesheet" href="style.css"></head><body><h1 id="title">北麓会员</h1><p><a href="points.html">积分不足</a></p></body></html>',
          ),
        },
        {
          name: 'style.css',
          data: Buffer.from('#title { color: rgb(18, 92, 48); }\n'),
        },
        {
          name: 'points.html',
          data: Buffer.from(
            '<!DOCTYPE html><html><head><link rel="stylesheet" href="style.css"></head><body><p id="reason">积分不够要说明原因</p></body></html>',
          ),
        },
      ])
      const submitted = asRecord(
        await agentData(devToken, 'submit_master_doc', {
          kind: 'prototype',
          note: '第一版原型',
          requirements: codes,
          fileName: 'prototype.zip',
          file: packaged.toString('base64'),
        }),
      )
      const preview = textOf(submitted, 'previewUrl')
      expect(preview).toMatch(/^http:\/\/127\.0\.0\.1:3102\//)
      await expect(
        callAgentTool(devToken, 'request_review', {
          version: 'v1.0',
          phase: 'prototype',
          selfCheck: '查询页',
          items: codes.map((requirement) => ({ requirement, links: [preview] })),
        }),
      ).rejects.toThrow(/原型预览地址/)
      const reviewId = await askReview(devToken, 'prototype', '自查：查询页在原型里。', codes)

      await side(pm).getByRole('link', { name: '主文档', exact: true }).click()
      await pm.getByRole('tab', { name: '原型', exact: true }).click()
      const frame = pm.frameLocator('iframe[title="预览"]')
      await expect(frame.locator('#title')).toHaveText('北麓会员')
      await expect(frame.locator('#title')).toHaveCSS('color', 'rgb(18, 92, 48)')
      await shoot(pm, '主文档-原型')
      await expect(pm.getByTestId('history')).toContainText('v1')

      await client.goto(`/projects/${project}/reviews/${reviewId}`)
      await passReview(client)
      await expectPassed(pm, 'prototype', '原型', codes)
    })

    await test.step('方案关', async () => {
      await startAll(devToken, 'design', codes)
      await callAgentTool(devToken, 'submit_master_doc', {
        kind: 'design',
        note: '第一版开发方案',
        requirements: codes,
        body: '# 北麓会员开发方案\n\n查询、兑换、不足说明分三个接口。\n',
      })
      const reviewId = await askReview(devToken, 'design', '方案写了三个接口。', codes)
      await devLead.goto(`/projects/${project}/reviews/${reviewId}`)
      await passReview(devLead)
      await expectPassed(pm, 'design', '方案', codes)
    })

    await test.step('开发', async () => {
      const created = recordsOf(
        asRecord(
          await agentData(devToken, 'create_task', {
            tasks: [
              {
                requirement: 'REQ-001',
                phase: 'development',
                name: '查询接口',
                doneWhen: '会员号能查出当前积分',
              },
              {
                requirement: 'REQ-002',
                phase: 'development',
                name: '兑换接口',
                doneWhen: '会员号能兑换一张券',
              },
              {
                requirement: 'REQ-003',
                phase: 'development',
                name: '不足提示',
                doneWhen: '积分不够时页面写出原因',
              },
            ],
          }),
        ).tasks,
      )
      for (const task of created) taskByReq.set(textOf(task, 'requirement'), textOf(task, 'ref'))
      const queryRef = taskByReq.get('REQ-001')
      const redeemRef = taskByReq.get('REQ-002')
      const shortfallRef = taskByReq.get('REQ-003')
      if (!queryRef || !redeemRef || !shortfallRef) throw new Error('a task ref is missing')

      await side(pm).getByRole('link', { name: '迭代', exact: true }).click()
      await pm.getByRole('button', { name: '新建迭代', exact: true }).first().click()
      const sprint = dialog(pm, '新建迭代')
      await sprint.locator('#sprint-version').selectOption('v1.0')
      await sprint.locator('#sprint-name').fill('第一周')
      await sprint.locator('#sprint-goal').fill('把查询、兑换和不足说明做完')
      await sprint.locator('#sprint-start').fill('2026-12-04')
      await sprint.locator('#sprint-end').fill('2026-12-18')
      await sprint.locator('.overlay-foot').getByRole('button', { name: '新建迭代' }).click()
      await expect(sprint).toBeHidden()
      await pm.getByRole('link', { name: 'S1 第一周', exact: true }).click()
      const unscheduled = pm
        .getByRole('heading', { name: '未排期', exact: true })
        .locator('xpath=ancestor::section[1]')
      for (const ref of [queryRef, redeemRef, shortfallRef]) {
        await unscheduled
          .getByRole('checkbox', { name: new RegExp(ref.replace('/', '\\/')) })
          .check()
      }
      await unscheduled.getByRole('button', { name: '加入迭代', exact: true }).click()
      const scheduled = pm
        .getByRole('heading', { name: '本迭代', exact: true })
        .locator('xpath=ancestor::section[1]')
      await expect(scheduled).toContainText(queryRef)
      await pm.getByRole('button', { name: '开始迭代', exact: true }).click()
      await expect(pm.getByRole('button', { name: '结束迭代', exact: true })).toBeVisible()
      await shoot(pm, '迭代')

      await startAll(devToken, 'development', codes)
      const evidence: Record<string, string> = {
        'REQ-001': queryEvidence,
        'REQ-002': redeemEvidence,
        'REQ-003': shortfallEvidence,
      }
      for (const code of codes) {
        const ref = taskByReq.get(code)
        if (!ref) throw new Error(`no task for ${code}`)
        await callAgentTool(devToken, 'claim_task', { task: ref })
        await callAgentTool(devToken, 'log_effort', {
          task: ref,
          hours: 2,
          note: '本迭代写完',
        })
      }
      await side(pm).getByRole('link', { name: '看板', exact: true }).click()
      await expect(pm.getByTestId('cell-REQ-001-development').locator('.sr-only')).toHaveText(
        '开发 进行中',
      )
      await shoot(pm, '看板-开发中')
      await shoot(pm, '看板-en', '何舟')
      for (const code of codes) {
        const ref = taskByReq.get(code)
        const line = evidence[code]
        if (!ref || !line) throw new Error(`missing evidence for ${code}`)
        await callAgentTool(devToken, 'complete_task', { task: ref, evidence: line })
      }

      await pm.goto(`/projects/${project}/tasks/${encodeURIComponent(queryRef)}`)
      await expect(pm.getByTestId('task-done-when')).toContainText('完成标准')
      await expect(pm.getByTestId('task-done-when')).toContainText('会员号能查出当前积分')
      const evidenceBlock = pm.getByTestId('task-evidence')
      await expect(evidenceBlock).toContainText('完成依据')
      await expect(evidenceBlock).toContainText(queryEvidence)
      await shoot(pm, '任务详情')

      const dependency = asRecord(
        await agentData(devToken, 'create_dependency', {
          name: '门店会员系统积分接口',
          party: '北麓门店',
          kind: 'system',
          status: 'waiting',
          needed: '测试商户号',
          requirements: ['REQ-001'],
        }),
      )
      dependencyId = textOf(dependency, 'id')
      await callAgentTool(devToken, 'report_blocker', {
        summary: '没有测试账号，联调不了',
        requirements: ['REQ-001'],
        dependencyId,
      })
      await pm.goto(`/projects/${project}/dependencies/${dependencyId}`)
      await expect(pm.getByTestId('dep-received')).toBeVisible()
      await expect(pm.getByTestId('dep-blockers')).toContainText('没有测试账号，联调不了')
      await expect(pm.getByTestId('dep-blockers')).toContainText('未解除')
      await shoot(pm, '外部依赖')
      await pm.getByTestId('dep-received').click()
      await pm.getByTestId('dep-clear-together').click()
      await expect(pm.getByTestId('dep-received')).toBeHidden()
      await expect(pm.getByTestId('dep-blockers')).toContainText('已解除')

      const reviewId = await askReview(devToken, 'development', '三个任务都写了完成依据。', codes)
      const link = await openReviewFromQueue(tester, /开发关验收/)
      await link.click()
      await expect(tester).toHaveURL(new RegExp(`/reviews/${reviewId}`))
      const tasks = tester.getByTestId('review-tasks')
      await expect(tasks.filter({ hasText: queryRef })).toContainText(queryEvidence)
      await expect(tasks.filter({ hasText: redeemRef })).toContainText(redeemEvidence)
      await expect(tasks.filter({ hasText: shortfallRef })).toContainText(shortfallEvidence)
      await shoot(tester, '阶段验收-开发关')
      await shoot(tester, '阶段验收-en', '宋禾')
      await passReview(tester)
      await expectPassed(pm, 'development', '开发', codes)
    })

    await test.step('测试', async () => {
      await callAgentTool(testToken, 'submit_master_doc', {
        kind: 'test_plan',
        note: '第一版测试方案',
        requirements: codes,
        body: '# 测试方案\n\n三条需求各一条用例。\n',
      })
      const caseTitles = ['会员号查出积分', '兑换一张券', '不足时写出原因']
      for (const [index, title] of caseTitles.entries()) {
        const requirement = codes[index]
        if (!requirement) throw new Error('missing requirement for a case')
        await callAgentTool(testToken, 'create_test_case', {
          requirement,
          title,
          steps: [{ action: `按「${title}」操作`, expected: '页面和需求一致' }],
        })
      }
      runCode = textOf(
        asRecord(
          await agentData(testToken, 'create_test_run', {
            name: '第一轮',
            version: 'v1.0',
            requirements: codes,
          }),
        ),
        'code',
      )
      expect(runCode).toBe('TR-1')

      await side(pm).getByRole('link', { name: '环境与发布', exact: true }).click()
      await createEnvironment(pm, '会员测试环境', 'test', '用测试会员号 M1001 登录')
      const testCard = pm.getByTestId('env-card').filter({ hasText: '会员测试环境' })
      await testCard.getByTestId('env-credential').click()
      const secret = dialog(pm, '新建机密信息')
      await secret.locator('#cred-name').fill('测试会员')
      await secret.locator('#cred-purpose').selectOption('test')
      await secret.getByRole('checkbox', { name: '允许 AI 读取', exact: true }).check()
      await secret.locator('#cred-secret').fill(testSecret)
      await secret.locator('.overlay-foot').getByRole('button', { name: '新建机密信息' }).click()
      await expect(secret).toBeHidden()
      await expect(testCard).toContainText('测试会员')
      await expect(testCard).toContainText('允许 AI 读取')
      await createEnvironment(pm, '会员生产环境', 'production', '生产只记发布，不放账号')

      const board = asRecord(await agentData(devToken, 'get_board', { version: 'v1.0' }))
      const environments = recordsOf(board.environments)
      const testEnv = environments.find((item) => textOf(item, 'purpose') === 'test')
      if (!testEnv) throw new Error('get_board has no test environment')
      expect(textOf(testEnv, 'name')).toBe('会员测试环境')
      expect(textOf(testEnv, 'note')).toContain('M1001')
      const credentials = recordsOf(testEnv.credentials)
      const credential = credentials[0]
      if (!credential) throw new Error('the test environment has no AI-readable credential')
      const credentialId = textOf(credential, 'id')
      const revealed = asRecord(
        await agentData(devToken, 'get_test_credential', { id: credentialId }),
      )
      expect(textOf(revealed, 'secret')).toBe(testSecret)
      await callAgentTool(devToken, 'record_deployment', {
        environment: textOf(testEnv, 'id'),
        version: 'v1.0',
        commit: 'a1b2c3d',
        result: 'success',
        note: '测试环境发布',
      })
      await pm.reload()
      await expect(pm.getByTestId('env-note').filter({ hasText: 'M1001' })).toBeVisible()
      await expect(pm.getByTestId('env-releases')).toContainText('a1b2c3d')
      await expect(pm.getByText(testSecret)).toHaveCount(0)
      await shoot(pm, '环境与发布')

      await tester.goto('/my')
      const cases = tester.getByRole('button', { name: /待执行用例/ })
      await expect(cases).toContainText(/[1-9]/)
      await cases.click()
      const caseLink = tester.getByRole('link', { name: /C-/ }).first()
      await expect(caseLink).toHaveAttribute('href', new RegExp(`/test-runs/${runCode}\\?case=`))
      await caseLink.click()
      await expect(tester).toHaveURL(new RegExp(`/test-runs/${runCode}`))

      let filed = false
      const remaining = new Set(caseTitles)
      while (remaining.size > 0) {
        const current = tester.getByTestId('run-current')
        const heading = (await current.locator('h2').innerText()).trim()
        const title = caseTitles.find((item) => heading.includes(item))
        if (!title || !remaining.has(title)) throw new Error(`unexpected case ${heading}`)
        const failing = title === '兑换一张券'
        if (failing) failCase = heading.split(' ')[0] ?? ''
        await current
          .getByRole('group', { name: '结果', exact: true })
          .getByRole('radio', {
            name: failing ? '失败' : '通过',
            exact: true,
          })
          .check()
        if (failing) {
          await tester.getByLabel('实际结果').fill('券没有发出去')
          await expect(tester.getByText('失败要写实际结果，开发才知道哪里不对。')).toBeVisible()
          await expect(tester.getByText('提缺陷', { exact: true })).toBeVisible()
          await shoot(tester, '测试单执行')
          await shoot(tester, '测试单执行-en', '宋禾')
          await tester.getByTestId('file-bug').click()
          const severity = dialog(tester, '提缺陷')
          await severity.getByRole('radio', { name: /2 严重/ }).check()
          await severity.getByTestId('confirm-bug').click()
          await expect(severity).toBeHidden()
          filed = true
        }
        const save = tester.getByTestId('save-result')
        await expect(save).toBeEnabled()
        await save.click()
        remaining.delete(title)
        // Saving moves to the next pending case. Wait for that, or the click lands on a disabled button.
        if (remaining.size > 0) await expect(current.locator('h2')).not.toContainText(title)
      }
      expect(filed).toBe(true)
      expect(failCase).not.toBe('')
      await expect(tester.getByTestId('run-done')).toHaveText('都执行完了')
      await expect(tester.getByTestId('run-current')).toContainText('预期结果')
      await expect(tester.getByTestId('run-current')).not.toContainText('expected:')

      const bugs = recordsOf(await agentData(devToken, 'list_bugs', {}))
      const bug = bugs.find((item) => textOf(item, 'title') === '兑换一张券')
      if (!bug) throw new Error('the filed bug is missing')
      bugCode = textOf(bug, 'code')
      await callAgentTool(devToken, 'resolve_bug', {
        bug: bugCode,
        resolution: 'fixed',
        rowVersion: numberOf(bug, 'rowVersion'),
      })
      await tester.goto(`/projects/${project}/bugs/${bugCode}`)
      await expect(detail(tester, '状态')).toContainText('已解决')
      const resolver = tester.getByTestId('bug-resolver')
      await expect(resolver).toContainText('AI（开发助手·严川）')
      await expect(tester.locator('.bug-steps')).toContainText('实际结果')
      await expect(tester.locator('.bug-steps')).toContainText('预期')
      await expect(tester.locator('.bug-steps')).toContainText('券没有发出去')
      await expect(tester.locator('.bug-steps')).not.toContainText('expected:')
      await shoot(tester, '缺陷详情')
      await tester.getByRole('button', { name: '关闭', exact: true }).click()
      const closeBug = dialog(tester, '关闭')
      await closeBug
        .locator('.overlay-foot')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(closeBug).toBeHidden()
      await expect(detail(tester, '状态')).toContainText('已关闭')

      await tester.goto(`/projects/${project}/test-runs/${runCode}?case=${failCase}`)
      await expect(tester.getByRole('heading', { name: '重新执行', exact: true })).toBeVisible()
      await expect(tester.getByTestId('last-result')).toContainText('失败')
      await expect(tester.getByTestId('last-result')).toContainText('券没有发出去')
      await tester
        .getByRole('group', { name: '结果', exact: true })
        .getByRole('radio', { name: '通过', exact: true })
        .check()
      await tester.getByLabel('实际结果').fill('补发后券已到账')
      await tester.getByTestId('save-result').click()
      const passedAgain = tester.getByTestId('last-result')
      await expect(passedAgain).toContainText('通过')
      await expect(passedAgain).toContainText('补发后券已到账')
      await expect(tester.getByTestId('run-done')).toHaveText('都执行完了')
      // The header and the case form both offer this once every case has a result.
      await tester
        .getByTestId('run-current')
        .getByRole('button', { name: '标为已完成', exact: true })
        .click()
      await tester.getByRole('alertdialog').getByTestId('confirm-action').click()
      await expect(tester.getByRole('button', { name: '标为已完成', exact: true })).toHaveCount(0)

      await startAll(testToken, 'testing', codes)
      const reviewId = await askReview(
        testToken,
        'testing',
        '失败的用例已重新通过，缺陷已关闭。',
        codes,
      )
      const clientLink = await openReviewFromQueue(client, /测试关验收/)
      await clientLink.click()
      await expect(client).toHaveURL(new RegExp(`/reviews/${reviewId}`))
      await expect(client.getByRole('heading', { name: /阶段验收/ })).toBeVisible()
      await shoot(client, '阶段验收-测试关')
      await passReview(client)
      const testerLink = await openReviewFromQueue(tester, /测试关验收/)
      await testerLink.click()
      await passReview(tester)
      await expectPassed(pm, 'testing', '测试', codes)
    })

    await test.step('上线', async () => {
      const board = asRecord(await agentData(devToken, 'get_board', { version: 'v1.0' }))
      const production = recordsOf(board.environments).find(
        (item) => textOf(item, 'purpose') === 'production',
      )
      if (!production) throw new Error('get_board has no production environment')
      await callAgentTool(devToken, 'record_deployment', {
        environment: textOf(production, 'id'),
        version: 'v1.0',
        commit: 'b2c3d4e',
        result: 'success',
        note: '上线。回滚：把版本退回上一包。',
      })
      const reviewId = await askReview(devToken, 'release', '生产发布已记下，含回滚办法。', codes)
      await pm.goto(`/projects/${project}/reviews/${reviewId}`)
      const release = pm.getByTestId('review-release')
      await expect(release).toContainText('b2c3d4e')
      await expect(release).toContainText('回滚')
      await shoot(pm, '阶段验收-上线关')
      await passReview(pm)
      await expectPassed(pm, 'release', '上线', codes)
    })

    await test.step('交付', async () => {
      await side(pm).getByRole('link', { name: '交付清单', exact: true }).click()
      await expect(pm.getByRole('heading', { name: /交付清单 · v1\.0/ })).toBeVisible()
      for (const line of [queryEvidence, redeemEvidence, shortfallEvidence]) {
        await expect(pm.getByText(line)).toBeVisible()
      }
      await expect(pm.getByText('用例 1').first()).toBeVisible()
      await expect(pm.getByText('100%').first()).toBeVisible()
      await shoot(pm, '交付清单')
      await shoot(pm, '交付清单-en', '何舟')

      const downloadPromise = pm.waitForEvent('download')
      await pm.getByTestId('delivery-csv').click()
      const download = await downloadPromise
      expect(download.suggestedFilename()).toBe('v1.0-delivery.csv')
      const file = await download.path()
      if (!file) throw new Error('csv download has no file')
      const csv = await readFile(file, 'utf8')
      expect(csv.startsWith('\uFEFF')).toBe(true)
      expect(csv).toContain('需求编号')
      expect(csv).toContain('完成依据')
      expect(csv).toContain('用例数')
      expect(csv).toContain('通过率')
      for (const line of [queryEvidence, redeemEvidence, shortfallEvidence]) {
        expect(csv).toContain(line)
      }

      const popupPromise = pm.waitForEvent('popup')
      await pm.getByTestId('delivery-print').click()
      const printed = await popupPromise
      await expect(printed).toHaveTitle(/交付清单/)
      await expect(printed).toHaveTitle(/Delivery/)
      await expect(printed.locator('body')).toContainText(queryEvidence)
      await expect(printed.locator('body')).toContainText('用例')
      await printed.close()

      await side(pm).getByRole('link', { name: '版本', exact: true }).click()
      const card = pm.locator('article').filter({
        has: pm.getByRole('heading', { name: 'v1.0', exact: true }),
      })
      await card.getByTestId('version-close').click()
      const closing = dialog(pm, '关闭版本 v1.0？')
      await expect(closing.getByTestId('version-close-confirm')).toBeEnabled()
      await closing.getByTestId('version-close-confirm').click()
      await expect(closing).toBeHidden()
      await expect(card).toContainText('已关闭')

      await side(pm).getByRole('link', { name: '设置', exact: true }).click()
      await pm.locator('#project-status').selectOption('closed')
      await pm.locator('#project-form').getByRole('button', { name: '保存', exact: true }).click()
      const closeProject = dialog(pm, `把项目“${projectName}”改成已关闭？`)
      await closeProject.getByRole('button', { name: '关闭项目', exact: true }).click()
      await expect(closeProject).toBeHidden()
      await expect(pm.locator('#project-status')).toHaveValue('closed')

      await side(pm).getByRole('link', { name: '看板', exact: true }).click()
      await expect(pm.locator('select').filter({ hasText: 'v1.0' })).toContainText('已关闭')
      await expect(pm.getByTestId('project-readonly')).toContainText('项目已关闭')
      await expect(pm.getByTestId('project-readonly')).toContainText('只读')
      await expect(pm.getByTestId('project-status')).toContainText('已关闭')
      await expect(pm.getByRole('button', { name: '申请验收', exact: true })).toHaveCount(0)
      await expect(pm.getByRole('button', { name: '登记需求', exact: true })).toHaveCount(0)
      await expect(pm.getByRole('button', { name: '建版本', exact: true })).toHaveCount(0)
      await expect(pm.getByRole('link', { name: '建版本', exact: true })).toHaveCount(0)
      const desktop = pm.viewportSize()!
      for (const width of [1280, 2560]) {
        await pm.setViewportSize({ width, height: 900 })
        const metrics = pm.locator('.work-metrics > .metric')
        await expect(metrics).toHaveCount(6)
        const rowCount = await metrics.evaluateAll(
          (items) => new Set(items.map((item) => item.getBoundingClientRect().top)).size,
        )
        expect(rowCount).toBe(1)
        await expect(pm.locator('.board-matrix')).toBeInViewport()
        expect(await pm.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
        const workbench = await pm.locator('.workbench').boundingBox()
        expect(workbench!.width).toBeLessThanOrEqual(1540)
      }
      await pm.setViewportSize(desktop)
      await shoot(pm, '看板-交付后')

      await side(pm).getByRole('link', { name: '主文档', exact: true }).click()
      await pm.getByRole('tab', { name: '原型', exact: true }).click()
      await expect(pm.getByTestId('history')).toContainText('v1')
      const baselines = pm.getByTestId('baseline-select')
      await expect(baselines).toContainText('v1.0 方案签字')
      await expect(baselines).toContainText('v1.0 关闭')
      if (!shots) expect(await shotStamp()).toBe(beforeShots)
    })
  } finally {
    await Promise.all(contexts.map((context) => context.close()))
  }
})
