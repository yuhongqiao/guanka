import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const phases = ['requirement', 'prototype', 'design', 'development', 'testing', 'release'].map(
  (phase) => ({ phase, criteria: [`${phase} 标准`] }),
)

const filled = {
  general: { systemName: '关卡', companyName: '示例公司', saved: true },
  access: { allowEveryone: false, saved: true },
  gates: { phases, saved: true },
  mail: {
    host: '127.0.0.1',
    port: 2525,
    encryption: 'none',
    username: 'mailer',
    from: 'bot@example.com',
    passwordSet: true,
    saved: true,
  },
  oidc: {
    enabled: true,
    issuer: 'https://idp.example',
    clientId: 'shop-client',
    clientSecretSet: true,
    secretUnreadable: false,
    buttonText: '用门店账号登录',
    emailDomains: ['shop.example'],
    autoCreate: false,
    callbackUrl: 'http://localhost:3000/api/auth/oidc/callback',
    saved: true,
  },
  signup: {
    allowSignup: false,
    emailDomains: ['example.com'],
    forcedByEnv: false,
    saved: true,
  },
}

const empty = {
  general: { systemName: '', companyName: '', saved: false },
  access: { allowEveryone: false, saved: false },
  gates: {
    phases: phases.map((phase) =>
      phase.phase === 'requirement'
        ? { phase: phase.phase, criteria: ['每条需求有编号和可检验的验收标准'] }
        : phase,
    ),
    saved: false,
  },
  mail: {
    host: '',
    port: 0,
    encryption: '',
    username: '',
    from: '',
    passwordSet: false,
    saved: false,
  },
  oidc: {
    enabled: false,
    issuer: '',
    clientId: '',
    clientSecretSet: false,
    secretUnreadable: false,
    buttonText: '',
    emailDomains: [],
    autoCreate: false,
    callbackUrl: 'http://localhost:3000/api/auth/oidc/callback',
    saved: false,
  },
  signup: { allowSignup: false, emailDomains: [], forcedByEnv: false, saved: false },
}

function answer(pack: typeof filled, url: URL, method: string, body: string) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
  if (method === 'PUT' && url.pathname.startsWith('/api/admin/settings/')) {
    const sent = JSON.parse(body) as Record<string, unknown>
    const key = url.pathname.split('/').at(-1) ?? ''
    const current = (pack as Record<string, unknown>)[key]
    const base =
      current !== null && typeof current === 'object' ? (current as Record<string, unknown>) : {}
    return json({ ...base, ...sent, saved: true })
  }
  if (method === 'POST' && url.pathname === '/api/admin/settings/mail/test') {
    const sent = JSON.parse(body) as { to?: string }
    if (sent.to === 'missing@example.com') {
      return json({ error: { code: 'SMTP_FAILED', message: '550 no such user' } }, 422)
    }
    return json({ sent: true })
  }
  const key = url.pathname.split('/').at(-1) ?? ''
  if (url.pathname.startsWith('/api/admin/settings/') && key in pack) {
    return json((pack as Record<string, unknown>)[key])
  }
  return json({ items: [], total: 0 })
}

async function submitNear(
  wrapper: { get: (selector: string) => { element: Element } },
  selector: string,
) {
  wrapper
    .get(selector)
    .element.closest('form')
    ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

function install(pack: typeof filled) {
  const seen: { url: string; method: string; body: string }[] = []
  stubFetch(async (url, init) => {
    const method = init?.method ?? 'GET'
    const body = typeof init?.body === 'string' ? init.body : ''
    seen.push({ url: url.pathname, method, body })
    return answer(pack, url, method, body)
  })
  return seen
}

beforeEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
})

afterEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  vi.unstubAllGlobals()
})

describe('admin settings', () => {
  it('shows loading, then an error', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/admin/settings/general') return new Promise<Response>(() => {})
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/admin/settings')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
      if (url.pathname.startsWith('/api/admin/settings/')) {
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/admin/settings')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    expect(failed.text()).toContain('重试')
    failed.unmount()
  })

  it('shows unsaved defaults, then each saved group', async () => {
    install(empty)
    const blank = await mountApp('/admin/settings')
    await vi.waitFor(() => expect(blank.text()).toContain('还没有保存'))
    const gates = blank.findAll('button').find((item) => item.text() === '默认过闸标准')
    await gates?.trigger('click')
    await vi.waitFor(() => expect(blank.text()).toContain('还没有保存。下面是默认标准'))
    expect(blank.get('textarea[name="criteria-requirement"]').element).toHaveProperty(
      'value',
      '每条需求有编号和可检验的验收标准',
    )
    const mail = blank.findAll('button').find((item) => item.text() === '邮件')
    await mail?.trigger('click')
    await vi.waitFor(() => expect(blank.text()).toContain('还没有配置邮件'))
    blank.unmount()

    const seen = install(filled)
    const data = await mountApp('/admin/settings')
    await vi.waitFor(() =>
      expect(data.get('input[name="systemName"]').element).toHaveProperty('value', '关卡'),
    )
    expect(data.get('input[name="companyName"]').element).toHaveProperty('value', '示例公司')
    await data.get('input[name="companyName"]').setValue('另一家公司')
    await submitNear(data, 'input[name="companyName"]')
    expect(seen.some((call) => call.body.includes('另一家公司'))).toBe(true)
    await vi.waitFor(() => expect(data.text()).toContain('已保存'))

    const access = data.findAll('button').find((item) => item.text() === '建项目')
    await access?.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('允许所有人建项目'))
    await data.get('input[name="allowEveryone"]').setValue(true)
    await submitNear(data, 'input[name="allowEveryone"]')
    expect(seen.some((call) => call.body.includes('"allowEveryone":true'))).toBe(true)

    const gateNav = data.findAll('button').find((item) => item.text() === '默认过闸标准')
    await gateNav?.trigger('click')
    await vi.waitFor(() =>
      expect(data.find('textarea[name="criteria-testing"]').exists()).toBe(true),
    )
    await data.get('textarea[name="criteria-testing"]').setValue('自定义测试')
    await submitNear(data, 'textarea[name="criteria-testing"]')
    expect(seen.some((call) => call.body.includes('自定义测试'))).toBe(true)

    const mailNav = data.findAll('button').find((item) => item.text() === '邮件')
    await mailNav?.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('已设置。留空表示不改。'))
    await submitNear(data, 'input[name="host"]')
    const mailSave = seen.filter((call) => call.url === '/api/admin/settings/mail')
    expect(mailSave.at(-1)?.body.includes('password')).toBe(false)
    await data.get('input[name="to"]').setValue('ada@example.com')
    await data
      .get('input[name="to"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(data.text()).toContain('测试邮件已发出'))
    await data.get('input[name="to"]').setValue('missing@example.com')
    await data
      .get('input[name="to"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(data.text()).toContain('邮件没有发出：550 no such user'))

    const oidc = data.findAll('button').find((item) => item.text() === '单点登录')
    await oidc?.trigger('click')
    await vi.waitFor(() => expect(data.find('input[name="callback"]').exists()).toBe(true))
    expect(data.get('input[name="callback"]').element).toHaveProperty(
      'value',
      'http://localhost:3000/api/auth/oidc/callback',
    )
    expect(data.text()).toContain('已设置。留空表示不改。')
    await submitNear(data, 'input[name="issuer"]')
    const oidcSave = seen.filter((call) => call.url === '/api/admin/settings/oidc')
    expect(oidcSave.at(-1)?.body.includes('clientSecret')).toBe(false)
    expect(oidcSave.at(-1)?.body.includes('shop.example')).toBe(true)

    const signup = data.findAll('button').find((item) => item.text() === '自助注册')
    await signup?.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('允许自助注册'))
    await data.get('input[name="allowSignup"]').setValue(true)
    await submitNear(data, 'input[name="allowSignup"]')
    expect(
      seen.some(
        (call) =>
          call.url === '/api/admin/settings/signup' && call.body.includes('"allowSignup":true'),
      ),
    ).toBe(true)
    data.unmount()
  })

  it('asks for the client secret again when the stored one cannot be opened', async () => {
    install({ ...filled, oidc: { ...filled.oidc, secretUnreadable: true } })
    const wrapper = await mountApp('/admin/settings?section=oidc')
    await vi.waitFor(() => expect(wrapper.text()).toContain('密钥需要重新填写'))
    expect(wrapper.text()).not.toContain('已设置。留空表示不改。')
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    install({ ...filled, oidc: { ...filled.oidc, secretUnreadable: true } })
    const english = await mountApp('/admin/settings?section=oidc')
    await vi.waitFor(() => expect(english.text()).toContain('The secret needs to be entered again'))
    english.unmount()
  })

  it('keeps the registration switch locked when the environment forces it open', async () => {
    install({
      ...filled,
      signup: { allowSignup: true, emailDomains: ['example.com'], forcedByEnv: true, saved: true },
    })
    const wrapper = await mountApp('/admin/settings?section=signup')
    await vi.waitFor(() => expect(wrapper.text()).toContain('由环境变量打开'))
    expect(wrapper.get('input[name="allowSignup"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('shows the English labels', async () => {
    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    install(empty)
    const wrapper = await mountApp('/admin/settings')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Not saved yet.'))
    expect(wrapper.text()).toContain('System settings')
    expect(wrapper.text()).toContain('General')
    expect(wrapper.text()).toContain('Save')
    wrapper.unmount()
  })
})
