import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, call, unwrap } from './client'

afterEach(() => {
  vi.unstubAllGlobals()
})

function stub(create: () => Response) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => create()),
  )
}

describe('unwrap', () => {
  it('returns data when the response is ok', () => {
    const data = { status: 'ok' as const }
    expect(
      unwrap({
        data,
        response: new Response(null, { status: 200 }),
      }),
    ).toBe(data)
  })

  it('uses the error body, then a non-empty status text, then the status code', () => {
    expect(() =>
      unwrap({
        error: { error: { code: 'NOT_FOUND', message: 'missing' } },
        response: new Response(null, { status: 404, statusText: 'Not Found' }),
      }),
    ).toThrow(expect.objectContaining({ status: 404, code: 'NOT_FOUND', message: 'missing' }))

    expect(() =>
      unwrap({
        error: undefined,
        response: new Response(null, { status: 502, statusText: 'Bad Gateway' }),
      }),
    ).toThrow(expect.objectContaining({ message: 'Bad Gateway', code: 'UNKNOWN' }))

    expect(() =>
      unwrap({
        error: '<html></html>',
        response: new Response(null, { status: 502, statusText: '' }),
      }),
    ).toThrow(expect.objectContaining({ message: 'HTTP 502', code: 'UNKNOWN' }))
  })
})

describe('call', () => {
  it('turns an empty 502 into ApiError', async () => {
    stub(
      () => new Response(null, { status: 502, statusText: '', headers: { 'content-length': '0' } }),
    )
    await expect(call(api.GET('/api/health'))).rejects.toBeInstanceOf(ApiError)
    await expect(call(api.GET('/api/health'))).rejects.toMatchObject({
      status: 502,
      code: 'UNKNOWN',
      message: 'HTTP 502',
    })
  })

  it('turns an HTML 502 into ApiError', async () => {
    stub(
      () =>
        new Response('<html><title>bad gateway</title></html>', {
          status: 502,
          statusText: '',
          headers: { 'content-type': 'text/html' },
        }),
    )
    await expect(call(api.GET('/api/health'))).rejects.toMatchObject({
      name: 'ApiError',
      status: 502,
      message: 'HTTP 502',
    })
  })
})
