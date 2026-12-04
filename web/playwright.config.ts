import { defineConfig } from '@playwright/test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { assertE2EDatabase, baseURL, databaseURL, ensureRun, serverEnv } from './e2e/env'

const root = dirname(fileURLToPath(import.meta.url))
const database = databaseURL()
assertE2EDatabase(database)
const run = ensureRun()
const screenshots = process.env.E2E_SCREENSHOTS === '1'

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 120_000,
  expect: { timeout: 15_000 },
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  outputDir: 'test-results',
  metadata: { runId: run.runId },
  use: {
    baseURL,
    viewport: { width: 1440, height: 900 },
    locale: 'zh-CN',
    // CountText reads this and jumps to the new number. The page fade still
    // lasts 120ms under reduced motion; the screenshot finishes that.
    ...(screenshots ? { reducedMotion: 'reduce' as const } : {}),
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { browserName: 'chromium', viewport: { width: 1440, height: 900 } },
    },
  ],
  webServer: {
    command: `"${process.execPath}" "${resolve(root, 'e2e/serve.ts')}"`,
    url: `${baseURL}/login`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: serverEnv(database, run.dataDir),
  },
})
