import { spawn } from 'node:child_process'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { recreateE2EDatabase } from './database.ts'

const binary = resolve(dirname(fileURLToPath(import.meta.url)), '../../bin/guanka')

function serve(): void {
  const child = spawn(binary, [], { stdio: 'inherit' })
  const stop = (signal: NodeJS.Signals) => {
    child.kill(signal)
  }
  process.on('SIGTERM', () => stop('SIGTERM'))
  process.on('SIGINT', () => stop('SIGINT'))
  child.on('exit', (code) => {
    process.exit(code ?? 1)
  })
}

recreateE2EDatabase()
  .then(serve)
  .catch((err: unknown) => {
    console.error(err instanceof Error ? err.message : 'failed to prepare guanka_e2e')
    process.exit(1)
  })
