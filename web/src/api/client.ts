import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

/** Error body every API route returns: `{ error: { code, message, details? } }`. */
export type ErrorBody = components['schemas']['ErrorBody']

export type FieldProblem = { location?: string; message?: string }

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details: FieldProblem[]

  constructor(status: number, code: string, message: string, details: FieldProblem[] = []) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

let onUnauthenticated: (() => void) | undefined
let onPasswordChange: (() => void) | undefined

/** Called when any request returns 401 UNAUTHENTICATED. Login failures use a different code. */
export function setUnauthorizedHandler(handler: () => void) {
  onUnauthenticated = handler
}

/** Called when a signed-in person must change the password before any other call. */
export function setPasswordHandler(handler: () => void) {
  onPasswordChange = handler
}

/**
 * Typed client for the Go API. Paths, parameters and bodies come from schema.d.ts,
 * which `pnpm gen:api` generates from ../api/openapi.yaml.
 */
export const api = createClient<paths>({
  baseUrl: window.location.origin,
  credentials: 'same-origin',
  // Look fetch up on every call so tests can stub it.
  fetch: (request) => globalThis.fetch(request),
})

api.use({
  onRequest({ request }) {
    if (
      request.method !== 'GET' &&
      request.method !== 'HEAD' &&
      !request.headers.has('content-type')
    ) {
      request.headers.set('Content-Type', 'application/json')
    }
    return request
  },
})

type Result<T> = {
  data?: T
  error?: unknown
  response: Response
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

/** Pull code and message only when the body really has that shape. */
function readDetails(body: Record<string, unknown>): FieldProblem[] {
  if (!Array.isArray(body.details)) return []
  return body.details.flatMap((item) => {
    if (!isRecord(item)) return []
    return [
      {
        location: typeof item.location === 'string' ? item.location : undefined,
        message: typeof item.message === 'string' ? item.message : undefined,
      },
    ]
  })
}

function readErrorBody(
  error: unknown,
): { code: string; message: string; details: FieldProblem[] } | undefined {
  if (!isRecord(error)) return undefined
  const body = error.error
  if (!isRecord(body)) return undefined
  const code = typeof body.code === 'string' ? body.code : ''
  const message = typeof body.message === 'string' ? body.message : ''
  if (code === '' && message === '') return undefined
  return { code: code || 'UNKNOWN', message, details: readDetails(body) }
}

/**
 * Return the data of a successful call, or throw an ApiError.
 * Success is response.ok: openapi-fetch leaves error undefined for an empty
 * error body, which used to look like success.
 */
export function unwrap<T>(result: Result<T>): T {
  if (result.response.ok) {
    return result.data as T
  }
  const fromBody = readErrorBody(result.error)
  const statusText = result.response.statusText.trim()
  const message = fromBody?.message || statusText || `HTTP ${result.response.status}`
  const error = new ApiError(
    result.response.status,
    fromBody?.code ?? 'UNKNOWN',
    message,
    fromBody?.details ?? [],
  )
  if (error.status === 401 && error.code === 'UNAUTHENTICATED') onUnauthenticated?.()
  if (error.code === 'PASSWORD_CHANGE_REQUIRED') onPasswordChange?.()
  throw error
}

/**
 * Run a typed request. openapi-fetch 0.17 turns an HTML error body into a string
 * (JSON.parse fails and is swallowed). If a later version throws instead, that
 * throw still becomes an ApiError.
 */
/**
 * POST that can finish after the page starts to close.
 * openapi-fetch does not set `keepalive`, so this uses `fetch` with the same
 * session cookie and JSON content type that `call` adds.
 */
export function postKeepalive(path: string, body?: unknown) {
  const headers = new Headers({ 'Content-Type': 'application/json' })
  return fetch(path, {
    method: 'POST',
    credentials: 'same-origin',
    keepalive: true,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
}

export async function call<T>(request: Promise<Result<T>>): Promise<T> {
  try {
    return unwrap(await request)
  } catch (err) {
    if (err instanceof ApiError) throw err
    const message = err instanceof Error && err.message.trim() !== '' ? err.message : 'HTTP 502'
    throw new ApiError(502, 'UNKNOWN', message)
  }
}

// Multipart uploads use a separate endpoint without a generated JSON request body.
export function uploadAttachment(
  project: string,
  objectType: string,
  objectId: string,
  file: File,
) {
  const body = new FormData()
  body.set('objectType', objectType)
  body.set('objectId', objectId)
  body.set('file', file)
  return call(
    fetch(`/api/projects/${project}/attachments`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'X-Guanka-Upload': '1' },
      body,
    }).then(async (response) => ({
      response,
      error: response.ok ? undefined : await response.json().catch(() => null),
    })),
  )
}
