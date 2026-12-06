import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'

export const e2eDatabase = 'guanka_e2e'
export const baseURL = 'http://127.0.0.1:3100'
export const adminEmail = 'ada@example.com'
export const adminPassword = 'correct-horse-1'
export const adminName = 'ada'

const defaultDatabaseURL = 'postgres://guanka:guanka@localhost:5432/guanka_e2e'

export function databaseURL(): string {
  const override = process.env.E2E_DATABASE_URL?.trim()
  return override && override !== '' ? override : defaultDatabaseURL
}

export function databaseName(raw: string): string {
  try {
    return decodeURIComponent(new URL(raw).pathname.replace(/^\//, ''))
  } catch {
    return ''
  }
}

/** Throws before any connection when the URL does not name guanka_e2e. */
export function assertE2EDatabase(raw: string): void {
  const name = databaseName(raw)
  if (name !== e2eDatabase) {
    throw new Error(
      `refusing to continue: database name is ${name || '(empty)'}, expected ${e2eDatabase}`,
    )
  }
}

export function maintenanceURL(raw: string): string {
  const parsed = new URL(raw)
  parsed.pathname = '/postgres'
  return parsed.toString()
}

export function ensureRun(): { runId: string; dataDir: string } {
  if (!process.env.E2E_RUN_ID) process.env.E2E_RUN_ID = Date.now().toString(36)
  if (!process.env.E2E_DATA_DIR) {
    process.env.E2E_DATA_DIR = mkdtempSync(`${tmpdir()}/guanka-e2e-`)
  }
  return { runId: process.env.E2E_RUN_ID, dataDir: process.env.E2E_DATA_DIR }
}

export function serverEnv(database: string, dataDir: string): Record<string, string> {
  const env: Record<string, string> = {}
  for (const [key, value] of Object.entries(process.env)) {
    if (value !== undefined) env[key] = value
  }
  return {
    ...env,
    HOST: '127.0.0.1',
    PORT: '3100',
    DATABASE_URL: database,
    APP_SECRET: 'e2e-app-secret-do-not-use-0123456789',
    PUBLIC_URL: baseURL,
    PROTOTYPE_URL: 'http://127.0.0.1:3102',
    DATA_DIR: dataDir,
    ADMIN_EMAIL: adminEmail,
    ADMIN_PASSWORD: adminPassword,
    WEB_DIR: '',
    ALLOW_SIGNUP: '',
  }
}
