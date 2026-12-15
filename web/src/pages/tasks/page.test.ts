import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { Router } from 'vue-router'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const task = {
  id: '00000000-0000-0000-0000-000000000021',
  code: 'T1',
  ref: 'REQ-001/T1',
  name: '结账',
  phase: 'development',
  status: 'in_progress',
  doneWhen: '能结账',
  rowVersion: 1,
  requirement: 'REQ-001',
  version: 'v1.0',
  assigneeName: '开发',
  priority: 1,
  dueOn: '2000-01-01',
  overdue: true,
  allowedActions: ['assign', 'log_effort'],
}

function page(url: URL, mode: 'empty' | 'data') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/tasks-export')) {
    return json({ filename: 'shop-tasks.csv', body: 'code,name\nT1,结账\n' })
  }
  if (url.pathname.endsWith('/task-imports')) {
    return json({
      lines: [
        {
          line: 2,
          ok: false,
          reason: 'unknown_requirement',
          name: '没有',
          requirement: 'REQ-404',
          phase: 'development',
        },
      ],
      tasks: [],
    })
  }
  if (url.pathname.endsWith('/tasks')) {
    const items = mode === 'data' ? [task] : []
    return json({ items, total: items.length })
  }
  if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

describe('tasks page', () => {
  it('puts the search in the address and the request', async () => {
    stubFetch((url) => page(url, 'data'))
    const wrapper = await mountApp('/projects/shop/tasks')
    await vi.waitFor(() => expect(wrapper.text()).toContain('结账'))
    await wrapper.get('input[name="q"]').setValue('结账')
    await vi.waitFor(() => {
      const hit = vi.mocked(fetch).mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return url.includes('/tasks?') && url.includes('q=')
      })
      expect(hit).toBe(true)
    })
    wrapper.unmount()
  })

  it('lists tasks, opens the board, and previews an import', async () => {
    stubFetch((url) => page(url, 'empty'))
    const empty = await mountApp('/projects/shop/tasks')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有任务'))
    empty.unmount()

    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:tasks')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    stubFetch((url) => page(url, 'data'))
    const data = await mountApp('/projects/shop/tasks')
    await vi.waitFor(() => expect(data.text()).toContain('结账'))
    expect(data.text()).toContain('逾期')
    const exportButton = data.findAll('button').find((button) => button.text() === '导出 CSV')
    await exportButton?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    expect(
      fetchMock.mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return url.includes('tasks-export')
      }),
    ).toBe(true)

    const board = data.findAll('button').find((button) => button.text() === '看板')
    await board?.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('待认领'))
    expect(data.text()).toContain('已验收')

    const importButton = data.findAll('button').find((button) => button.text() === '批量导入')
    await importButton?.trigger('click')
    const area = data.find('textarea')
    await area.setValue('REQ-404,development,没有,完成,,,')
    const preview = data.findAll('button').find((button) => button.text() === '预览')
    await preview?.trigger('click')
    await flushPromises()
    expect(data.text()).toContain('需求不存在')
  })

  it('previews the plan columns of an import', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [{ id: 'v1', code: 'v1', status: 'open', scope: '', phases: [] }],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/task-imports')) {
        return json({
          newLines: ['收银'],
          tasks: [],
          lines: [
            {
              line: 2,
              ok: true,
              name: '结账',
              requirement: '',
              phase: 'development',
              assignee: '',
              doneWhen: '',
              due: '2026-12-12',
              estimate: '',
              wbs: '1.1',
              wbsNote: '表里是 2.1，导入后是 1.1',
              lineName: '收银',
              start: '2026-12-08',
              predecessors: '1.2 SS',
            },
            {
              line: 3,
              ok: false,
              name: '找零',
              requirement: '',
              phase: 'development',
              assignee: '',
              doneWhen: '',
              due: '',
              estimate: '',
              reason: 'unknown predecessor 9.9 in this version',
            },
          ],
        })
      }
      if (url.pathname.endsWith('/tasks')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks?version=v1')
    await vi.waitFor(() => expect(page.text()).toContain('还没有任务'))
    const importButton = page.findAll('button').find((button) => button.text() === '批量导入')
    await importButton?.trigger('click')
    await page.find('textarea').setValue('development,结账')
    const preview = page.findAll('button').find((button) => button.text() === '预览')
    await preview?.trigger('click')
    await flushPromises()
    const table = page.get('[data-testid="import-preview"]')
    expect(page.text()).toContain('导入到 v1')
    expect(page.text()).toContain('会新建主线：收银')
    expect(table.text()).toContain('WBS')
    expect(table.text()).toContain('1.1')
    expect(table.text()).toContain('表里是 2.1')
    expect(table.text()).toContain('收银')
    expect(table.text()).toContain('2026-12-08')
    expect(table.text()).toContain('1.2 SS')
    expect(table.text()).toContain('找不到前置 9.9')
    page.unmount()
  })

  it('drags a card to claim, release, and complete, and leaves it when the drop is refused', async () => {
    const waiting = {
      ...task,
      status: 'not_started',
      overdue: false,
      dueOn: '',
      assigneeName: '',
    }
    const doing = {
      ...task,
      id: '00000000-0000-0000-0000-000000000022',
      code: 'T2',
      ref: 'REQ-001/T2',
      name: '对账',
      status: 'in_progress',
      overdue: false,
      dueOn: '2026-12-01',
    }
    const posted: string[] = []
    stubFetch((url, init) => {
      const path = url.pathname
      if (path.endsWith('/claim')) {
        return json({ error: { code: 'TASK_ALREADY_CLAIMED', message: 'taken' } }, 409)
      }
      if (path.endsWith('/release') || path.endsWith('/complete')) {
        posted.push(`${path} ${String(init?.body ?? '')}`)
        return json(doing)
      }
      if (path.endsWith('/tasks')) return json({ items: [waiting, doing], total: 2 })
      return page(url, 'empty')
    })
    const wrapper = await mountApp('/projects/shop/tasks?view=board')
    await vi.waitFor(() => expect(wrapper.text()).toContain('结账'))

    const column = (name: string) => {
      const found = wrapper.findAll('section').find((section) => {
        return section.element.querySelector(':scope > h2')?.textContent?.trim() === name
      })
      expect(found, name).toBeTruthy()
      return found!
    }
    const drag = async (from: string, name: string, to: string) => {
      const card = column(from)
        .findAll('article')
        .find((item) => item.text().includes(name))
      expect(card, name).toBeTruthy()
      await card!.trigger('dragstart')
      await column(to).trigger('drop')
    }

    await drag('待认领', '结账', '已验收')
    expect(wrapper.text()).toContain('不能拖到已验收。验收通过后任务才会到这一列。')
    expect(column('待认领').text()).toContain('结账')
    expect(posted).toEqual([])

    await drag('待认领', '结账', '进行中')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('任务已经被别人认领'))
    expect(column('待认领').text()).toContain('结账')

    await drag('进行中', '对账', '待认领')
    await flushPromises()
    expect(posted.some((line) => line.includes('/release'))).toBe(true)

    await drag('进行中', '对账', '已完成')
    await vi.waitFor(() => expect(wrapper.text()).toContain('完成依据'))
    await wrapper.get('textarea').setValue('写完了对账')
    const finish = wrapper.findAll('button').find((button) => button.text() === '完成')
    expect(finish).toBeTruthy()
    await finish!.trigger('click')
    await flushPromises()
    expect(posted.some((line) => line.includes('/complete') && line.includes('写完了对账'))).toBe(
      true,
    )
    wrapper.unmount()
  })

  it('writes a sprint once in the filter when its name matches its code', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/sprints')) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-0000000000s1',
              code: 'S1',
              name: '第一周',
              version: 'v1.0',
            },
            {
              id: '00000000-0000-0000-0000-0000000000s3',
              code: 'S3',
              name: 'S3',
              version: 'v1.1',
            },
          ],
          total: 2,
        })
      }
      return page(url, 'empty')
    })
    const wrapper = await mountApp('/projects/shop/tasks')
    await vi.waitFor(() =>
      expect(wrapper.get('select[name="sprint"]').text()).toContain('v1.0 S1 第一周'),
    )
    const options = wrapper.get('select[name="sprint"]').text()
    expect(options).toContain('v1.1 S3')
    expect(options).not.toContain('S3 S3')
    await wrapper.get('select[name="sprint"]').setValue('current')
    await vi.waitFor(() => {
      const hit = vi.mocked(fetch).mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return url.includes('/tasks?') && url.includes('sprint=current')
      })
      expect(hit).toBe(true)
    })
    const board = wrapper.findAll('button').find((button) => button.text() === '看板')
    await board?.trigger('click')
    await vi.waitFor(() => {
      const hit = vi.mocked(fetch).mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return (
          url.includes('/tasks?') && url.includes('sprint=current') && url.includes('limit=200')
        )
      })
      expect(hit).toBe(true)
    })
    wrapper.unmount()
  })

  it('keeps every version in the address and still defaults to the open one', async () => {
    const checkout = { ...task, name: '结账', version: 'v1.0' }
    const exchange = {
      ...task,
      id: '00000000-0000-0000-0000-000000000022',
      code: 'T2',
      ref: 'REQ-002/T1',
      name: '换一件',
      requirement: 'REQ-002',
      version: 'v1.1',
    }
    stubFetch((url) => {
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            { id: '00000000-0000-0000-0000-0000000000a1', code: 'v1.0', status: 'closed' },
            { id: '00000000-0000-0000-0000-0000000000a2', code: 'v1.1', status: 'open' },
          ],
          total: 2,
        })
      }
      if (url.pathname.endsWith('/tasks')) {
        const version = url.searchParams.get('version')
        const items = [checkout, exchange].filter(
          (item) => !version || version === 'all' || item.version === version,
        )
        return json({ items, total: items.length })
      }
      return page(url, 'data')
    })

    const opened = await mountApp('/projects/shop/tasks?version=all')
    await vi.waitFor(() => expect(opened.text()).toContain('结账'))
    expect(opened.text()).toContain('换一件')
    expect((opened.get('select[name="version"]').element as HTMLSelectElement).value).toBe('all')
    expect(routeQuery(opened).version).toBe('all')
    expect(taskRequests().some((url) => url.includes('version=all'))).toBe(true)

    vi.mocked(fetch).mockClear()
    const fresh = await mountApp('/projects/shop/tasks')
    await vi.waitFor(() => expect(routeQuery(fresh).version).toBe('v1.1'))
    expect((fresh.get('select[name="version"]').element as HTMLSelectElement).value).toBe('v1.1')
    await vi.waitFor(() => {
      expect(fresh.text()).toContain('换一件')
      expect(fresh.text()).not.toContain('结账')
    })

    expect(taskRequests().filter((url) => /\/tasks\?/.test(url))).toHaveLength(1)
    expect(taskRequests().some((url) => /\/requirements(\?|$)/.test(url))).toBe(false)
    await fresh.get('select[name="version"]').setValue('all')
    await vi.waitFor(() => expect(routeQuery(fresh).version).toBe('all'))
    await vi.waitFor(() => expect(fresh.text()).toContain('结账'))
    expect(fresh.text()).toContain('换一件')
    const exportButton = fresh.findAll('button').find((button) => button.text() === '导出 CSV')
    await exportButton?.trigger('click')
    await flushPromises()
    expect(
      taskRequests().some((url) => url.includes('tasks-export') && url.includes('version=all')),
    ).toBe(true)
    opened.unmount()
    fresh.unmount()
  })
})

function routeQuery(wrapper: VueWrapper) {
  const router = wrapper.vm.$.appContext.config.globalProperties.$router as Router
  return router.currentRoute.value.query
}

function taskRequests() {
  return vi
    .mocked(fetch)
    .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
}
