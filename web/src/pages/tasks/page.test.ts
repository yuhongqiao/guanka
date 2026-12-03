import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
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
    wrapper.unmount()
  })
})
