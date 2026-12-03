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

export async function callAgentTool(
  token: string,
  name: string,
  args: Record<string, unknown>,
): Promise<ToolResult> {
  const client = new Client({ name: 'guanka-e2e', version: '0.0.0' })
  const transport = new StreamableHTTPClientTransport(new URL(`${baseURL}/mcp`), {
    requestInit: { headers: { Authorization: `Bearer ${token}` } },
  })
  await client.connect(transport)
  try {
    const result = asResult(await client.callTool({ name, arguments: args }))
    if (result.isError) {
      const detail = (result.content ?? []).map((item) => item.text ?? '').join('\n')
      throw new Error(`${name} failed: ${detail}`)
    }
    return result
  } finally {
    await client.close()
  }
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
