import { assertE2EDatabase, databaseURL } from './env'

// Playwright 1.65 starts webServer, and waits until it listens, before globalSetup.
// Dropping the database here would delete the one the server already migrated.
// serve.ts recreates guanka_e2e and then starts bin/guanka.
export default function globalSetup(): void {
  assertE2EDatabase(databaseURL())
}
