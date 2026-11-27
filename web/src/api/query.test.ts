import { describe, expect, it } from 'vitest'
import { ApiError } from './client'
import { retryQuery } from './query'

describe('retryQuery', () => {
  it('does not retry an ApiError below 500', () => {
    expect(retryQuery(0, new ApiError(403, 'FORBIDDEN', 'no'))).toBe(false)
    expect(retryQuery(0, new ApiError(404, 'NOT_FOUND', 'missing'))).toBe(false)
    expect(retryQuery(0, new ApiError(422, 'VALIDATION_FAILED', 'bad'))).toBe(false)
  })

  it('retries a 5xx ApiError and other errors up to three times', () => {
    expect(retryQuery(0, new ApiError(500, 'INTERNAL', 'down'))).toBe(true)
    expect(retryQuery(2, new ApiError(503, 'INTERNAL', 'down'))).toBe(true)
    expect(retryQuery(3, new ApiError(500, 'INTERNAL', 'down'))).toBe(false)
    expect(retryQuery(0, new Error('network'))).toBe(true)
  })
})
