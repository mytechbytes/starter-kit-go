// Browser tests of the running application: web server, API and databases together. Start them first (`make up`).
// They use the Google Chrome already installed, so nothing is downloaded.
import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: '.',
  // The core's tests, and each module's in its own folder.
  testMatch: ['e2e/**/*.spec.ts', 'src/modules/*/e2e/**/*.spec.ts'],
  reporter: 'list',
  workers: 1,
  // A test that fails leaves what it saw: a screenshot, a trace, and a description of the page, in test-results/.
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:5180', channel: 'chrome',
    screenshot: 'only-on-failure', trace: 'retain-on-failure',
  },
})
