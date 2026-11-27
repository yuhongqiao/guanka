import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

/** Error body every API route returns: `{ error: { code, message, details? } }`. */
export type ErrorBody = components['schemas']['ErrorBody']

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

/**
 * Typed client for the Go API. Paths, parameters and bodies come from schema.d.ts,
 * which `pnpm gen:api` generates from ../api/openapi.yaml.
 */
export const api = createClient<paths>({
  baseUrl: window.location.origin,
  // Look fetch up on every call so tests can stub it.
  fetch: (request) => globalThis.fetch(request),
})

type Result<T> =
  | { data: T; error?: never; response: Response }
  | { data?: never; error: unknown; response: Response }

/** Return the data of a successful call, or throw an ApiError with the server's code. */
export function unwrap<T>(result: Result<T>): T {
  if (result.error === undefined) {
    return result.data as T
  }
  const body = result.error as Partial<ErrorBody> | undefined
  throw new ApiError(
    result.response.status,
    body?.error?.code ?? 'UNKNOWN',
    body?.error?.message ?? result.response.statusText,
  )
}
