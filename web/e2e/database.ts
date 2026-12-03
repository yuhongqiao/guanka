import { Client } from 'pg'
import { assertE2EDatabase, databaseURL, maintenanceURL } from './env.ts'

const terminate =
  "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'guanka_e2e' AND pid <> pg_backend_pid()"

async function recreate(admin: Client) {
  await admin.query(terminate)
  for (let attempt = 0; attempt < 5; attempt += 1) {
    try {
      await admin.query('DROP DATABASE IF EXISTS guanka_e2e')
      await admin.query('CREATE DATABASE guanka_e2e')
      return
    } catch (err) {
      if (attempt === 4) throw err
      await admin.query(terminate)
      await new Promise((resolve) => {
        setTimeout(resolve, 200)
      })
    }
  }
}

/** Drops and recreates guanka_e2e. Refuses before connecting when the URL names another database. */
export async function recreateE2EDatabase(): Promise<void> {
  const url = databaseURL()
  assertE2EDatabase(url)
  const admin = new Client({ connectionString: maintenanceURL(url) })
  await admin.connect()
  try {
    await recreate(admin)
  } finally {
    await admin.end()
  }
}
