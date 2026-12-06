import { Client } from '@modelcontextprotocol/sdk/client/index.js'
import { StreamableHTTPClientTransport } from '@modelcontextprotocol/sdk/client/streamableHttp.js'
import { baseURL } from './env'

type ToolContent = { type: string; text?: string }

export type ToolResult = {
  isError?: boolean
  content?: ToolContent[]
  structuredContent?: Record<string, unknown>
}

function asResult(value: unknown): ToolResult {
  if (typeof value !== 'object' || value === null) throw new Error('MCP tool returned nothing')
  return value as ToolResult
}

// One session per token. Opening a Streamable HTTP session costs several
// requests before the tool call, and the server allows 120 a minute.
const sessions = new Map<string, Promise<Client>>()

function sessionFor(token: string): Promise<Client> {
  const existing = sessions.get(token)
  if (existing) return existing
  const pending = openSession(token).catch((error: unknown) => {
    sessions.delete(token)
    throw error
  })
  sessions.set(token, pending)
  return pending
}

async function openSession(token: string): Promise<Client> {
  const client = new Client({ name: 'guanka-e2e', version: '0.0.0' })
  const transport = new StreamableHTTPClientTransport(new URL(`${baseURL}/mcp`), {
    requestInit: { headers: { Authorization: `Bearer ${token}` } },
  })
  await client.connect(transport)
  return client
}

export async function callAgentTool(
  token: string,
  name: string,
  args: Record<string, unknown>,
): Promise<ToolResult> {
  const client = await sessionFor(token)
  try {
    const result = asResult(await client.callTool({ name, arguments: args }))
    if (result.isError) {
      const detail = (result.content ?? []).map((item) => item.text ?? '').join('\n')
      throw new Error(`${name} failed: ${detail}`)
    }
    return result
  } catch (error) {
    if (error instanceof Error && error.message.startsWith(`${name} failed:`)) throw error
    sessions.delete(token)
    await client.close().catch(() => undefined)
    throw error
  }
}

/** Prefer the text JSON. A list cannot ride in structuredContent. */
export function toolData(result: ToolResult): unknown {
  for (const item of result.content ?? []) {
    if (item.type !== 'text' || !item.text) continue
    try {
      return JSON.parse(item.text) as unknown
    } catch {
      continue
    }
  }
  if (result.structuredContent !== undefined) return result.structuredContent
  throw new Error('MCP tool result has no JSON')
}

export function toolCode(result: ToolResult): string {
  const structured = result.structuredContent?.code
  if (typeof structured === 'string' && structured !== '') return structured
  for (const item of result.content ?? []) {
    if (item.type !== 'text' || !item.text) continue
    let parsed: unknown
    try {
      parsed = JSON.parse(item.text)
    } catch {
      continue
    }
    if (typeof parsed !== 'object' || parsed === null || !('code' in parsed)) continue
    if (typeof parsed.code === 'string' && parsed.code !== '') return parsed.code
  }
  throw new Error('MCP tool result has no code')
}
