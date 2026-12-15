import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'

const phases = ['requirement', 'prototype', 'design', 'development', 'testing', 'release']

function phaseRows(requirementPassed = false) {
  return phases.map((phase) => ({
    phase,
    status:
      phase === 'requirement' ? (requirementPassed ? 'passed' : 'in_progress') : 'not_started',
    rowVersion: phase === 'requirement' && requirementPassed ? 2 : 1,
    backfilled: phase === 'requirement' && requirementPassed,
    ...(phase === 'requirement' && requirementPassed ? { passedOn: '2026-11-20' } : {}),
  }))
}

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店收银',
  myRole: 'manager',
  onboarding: true,
  template: 'zh-CN',
}

function windowView(mode: 'data' | 'empty' | 'guest') {
  return {
    onboarding: true,
    template: 'zh-CN',
    publicUrl: 'http://localhost:3000',
    instructions: '服务器上的中文说明',
    repoBound: mode === 'data',
    lastSyncOk: mode === 'data',
    lastSyncAt: mode === 'data' ? '2026-11-30T01:00:00Z' : '',
    importedRequirements: mode === 'empty' ? 0 : 1,
    backfilledPhases: 0,
    dependencies: mode === 'empty' ? 0 : 1,
    allowedActions: mode === 'guest' ? ['download'] : ['download', 'backfill', 'finish'],
    requirements:
      mode === 'empty'
        ? []
        : [
            {
              code: 'REQ-001',
              name: '结账',
              version: 'v1.0',
              source: 'import',
              phases: phaseRows(),
            },
            {
              code: 'REQ-002',
              name: '还在池里',
              version: '',
              source: 'import',
              phases: phaseRows(),
            },
          ],
  }
}

function page(
  url: URL,
  init: RequestInit | undefined,
  mode: 'hang' | 'error' | 'empty' | 'data' | 'guest',
) {
  if (mode === 'hang' && url.pathname.endsWith('/onboarding'))
    return new Promise<Response>(() => {})
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop/onboarding') {
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'POST') return json(windowView('data'))
    return json(windowView(mode === 'guest' ? 'guest' : mode === 'empty' ? 'empty' : 'data'))
  }
  if (url.pathname.endsWith('/onboarding/backfill') && init?.method === 'POST') {
    return json(windowView('data'))
  }
  if (url.pathname.endsWith('/onboarding/finish') && init?.method === 'POST') {
    return json({ ...windowView('data'), onboarding: false, allowedActions: ['download'] })
  }
  if (url.pathname.endsWith('/repo-template')) {
    return new Response(new Blob(['zip']), {
      status: 200,
      headers: { 'content-type': 'application/zip' },
    })
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('onboarding page', () => {
  it('shows loading, an error, and the instructions when nothing is imported', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(empty.get('[data-testid="instructions"]').element).toBeTruthy())
    expect(empty.get('[data-testid="instructions"]').attributes('aria-label')).toBeTruthy()
    const text = empty.get('[data-testid="instructions"]').element as HTMLTextAreaElement
    expect(text.value).toContain('GUANKA_TOKEN')
    expect(text.value).toContain('create_requirement')
    expect(text.value).toContain('pool')
    expect(text.value).toContain('import')
    expect(text.value).toContain('create_dependency')
    expect(text.value).toContain('create_task')
    expect(text.value).not.toContain('服务器上的中文说明')
    expect(empty.text()).toContain('还没有导入需求')
    expect(empty.find('a[href="/projects/shop/onboarding"]').exists()).toBe(true)
    empty.unmount()
  })

  it('records a pass date, then ends the window', async () => {
    const bodies: { path: string; body: string }[] = []
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:shop')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
    stubFetch((url, init) => {
      if (init?.method === 'POST')
        bodies.push({ path: url.pathname, body: String(init.body ?? '') })
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    expect(wrapper.text()).toContain('已导入的需求')
    expect(wrapper.text()).toContain('还在需求池里')
    const pool = wrapper.get('[data-testid="phase-REQ-002-requirement"]').get('input')
    expect((pool.element as HTMLInputElement).disabled).toBe(true)
    await wrapper.get('[data-testid="phase-REQ-001-requirement"]').get('input').setValue(true)
    await wrapper.get('[data-testid="backfill-open"]').trigger('click')
    await wrapper.get('[data-testid="backfill-date-REQ-001-requirement"]').setValue('2026-11-20')
    await wrapper
      .get('[data-testid="backfill-evidence-REQ-001-requirement"]')
      .setValue('甲方 11-20 会议确认')
    await wrapper.get('[data-testid="backfill-submit"]').trigger('click')
    expect(wrapper.text()).toContain('通过日期用你填的那天')
    await wrapper.get('[data-testid="backfill-confirm"]').trigger('click')
    await flushPromises()
    const sent = bodies.find((item) => item.path.endsWith('/backfill'))
    expect(JSON.parse(sent?.body ?? '{}')).toEqual({
      items: [
        {
          requirement: 'REQ-001',
          phase: 'requirement',
          passedOn: '2026-11-20',
          evidence: '甲方 11-20 会议确认',
          rowVersion: 1,
        },
      ],
    })

    await wrapper.get('[data-testid="finish"]').trigger('click')
    expect(wrapper.text()).toContain('结束后不能再补录')
    await wrapper.get('[data-testid="finish-confirm"]').trigger('click')
    await flushPromises()
    expect(bodies.some((item) => item.path.endsWith('/finish'))).toBe(true)

    await wrapper.get('[data-testid="template-download"]').trigger('click')
    await flushPromises()
    expect(URL.createObjectURL).toHaveBeenCalled()
    wrapper.unmount()
  })

  it('hides recording when the person cannot manage the project', async () => {
    stubFetch((url, init) => page(url, init, 'guest'))
    const wrapper = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    expect(wrapper.find('[data-testid="finish"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="backfill-open"]').exists()).toBe(false)
    const box = wrapper.get('[data-testid="phase-REQ-001-requirement"]').get('input')
    expect((box.element as HTMLInputElement).disabled).toBe(true)
    expect(wrapper.find('[data-testid="template-download"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('puts the backfill confirm above the drawer and keeps the draft on cancel', async () => {
    const bodies: { path: string; body: string }[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST')
        bodies.push({ path: url.pathname, body: String(init.body ?? '') })
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/onboarding')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    await wrapper.get('[data-testid="phase-REQ-001-requirement"]').get('input').setValue(true)
    await wrapper.get('[data-testid="backfill-open"]').trigger('click')
    await wrapper.get('[data-testid="backfill-date-REQ-001-requirement"]').setValue('2026-11-20')
    await wrapper
      .get('[data-testid="backfill-evidence-REQ-001-requirement"]')
      .setValue('甲方 11-20 会议确认')
    await wrapper.get('[data-testid="backfill-submit"]').trigger('click')
    const sheet = overlayPanel(wrapper.element, '补录')
    const dialog = overlayPanel(wrapper.element, '确认补录')
    expect(Number(dialog.dataset.overlayOrder)).toBeGreaterThan(Number(sheet.dataset.overlayOrder))
    expect(Number(dialog.style.zIndex)).toBeGreaterThan(Number(sheet.style.zIndex))
    const cancel = [...dialog.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === '取消',
    )
    cancel?.click()
    await flushPromises()
    expect(wrapper.element.querySelector('[aria-label="确认补录"]')).toBeNull()
    expect(overlayPanel(wrapper.element, '补录')).toBeTruthy()
    expect(
      (wrapper.get('[data-testid="backfill-date-REQ-001-requirement"]').element as HTMLInputElement)
        .value,
    ).toBe('2026-11-20')
    expect(
      (
        wrapper.get('[data-testid="backfill-evidence-REQ-001-requirement"]')
          .element as HTMLTextAreaElement
      ).value,
    ).toBe('甲方 11-20 会议确认')
    expect(bodies.some((item) => item.path.endsWith('/backfill'))).toBe(false)

    await wrapper.get('[data-testid="backfill-submit"]').trigger('click')
    await wrapper.get('[data-testid="backfill-confirm"]').trigger('click')
    await flushPromises()
    const sent = bodies.find((item) => item.path.endsWith('/backfill'))
    expect(JSON.parse(sent?.body ?? '{}')).toEqual({
      items: [
        {
          requirement: 'REQ-001',
          phase: 'requirement',
          passedOn: '2026-11-20',
          evidence: '甲方 11-20 会议确认',
          rowVersion: 1,
        },
      ],
    })
    wrapper.unmount()
  })
})
